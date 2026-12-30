package main

import (
	"bytes"
	"compress/flate"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Ident é o veredito sobre um arquivo: sistema certo, dúvida (o usuário escolhe) ou recusa.
type Ident struct {
	Sis     string   // "bios" para arquivos de BIOS
	Opcoes  []string // dúvida
	Erro    string   // recusado, com o motivo
	Nada    bool     // não é jogo (texto, foto...)
	Cru     bool     // imagem de CD com setores de 2352 bytes
	Msg     string
	Destino string // nome exigido pelo emulador, dentro de bios
}

var (
	opDisco   = []string{"ps1", "ps2", "psp", "ps3", "gc", "wii", "xbox"}
	opCartu   = []string{"nes", "snes", "n64", "gb", "gbc", "gba", "nds", "md", "sms", "pce", "ws"}
	extDireta = map[string]string{"nes": "nes", "fds": "nes", "unf": "nes", "unif": "nes", "sfc": "snes", "smc": "snes", "swc": "snes", "fig": "snes",
		"gb": "gb", "sgb": "gb", "gbc": "gbc", "cgb": "gbc", "gba": "gba", "agb": "gba", "z64": "n64", "n64": "n64", "v64": "n64", "nds": "nds",
		"gen": "md", "smd": "md", "sms": "sms", "gg": "sms", "pce": "pce", "sgx": "pce", "ws": "ws", "wsc": "ws", "vpk": "vita",
		"wua": "wiiu", "wux": "wiiu", "wud": "wiiu", "rpx": "wiiu", "3dsx": "3ds", "zcci": "3ds", "xiso": "xbox"}
	extRecusa = map[string]string{
		"rvz": "está danificado", "gcm": "está danificado", "gcz": "está danificado", "wbfs": "está danificado",
		"wia": "está danificado", "nsp": "é de Nintendo Switch, que não tem suporte", "xci": "é de Nintendo Switch, que não tem suporte",
		"3ds": "está danificado", "cci": "está danificado", "cxi": "está danificado", "cia": "é um instalador de 3DS (CIA). O emulador só abre .3ds ou .cci",
		"gdi": "é de Dreamcast, que ainda não está no Fliperama", "cdi": "é de Dreamcast, que ainda não está no Fliperama",
		"ips": "é uma modificação (patch), não o jogo", "bps": "é uma modificação (patch), não o jogo", "xdelta": "é uma modificação (patch), não o jogo", "ppf": "é uma modificação (patch), não o jogo",
		"exe": "é um programa, não uma ROM. Ele não foi aberto", "msi": "é um programa, não uma ROM. Ele não foi aberto", "bat": "é um programa, não uma ROM. Ele não foi aberto", "scr": "é um programa, não uma ROM. Ele não foi aberto",
		"ecm": "está compactado em ECM. Descompacte antes de adicionar", "mdf": "está em formato MDF. Converta para BIN/CUE ou ISO", "nrg": "está em formato NRG. Converta para BIN/CUE ou ISO"}
)

var (
	logoGB     = []byte{0xCE, 0xED, 0x66, 0x66, 0xCC, 0x0D}
	magicoGC   = []byte{0xC2, 0x33, 0x9F, 0x3D}
	magicoWii  = []byte{0x5D, 0x1C, 0x9E, 0xA3}
	magicoXbox = "MICROSOFT*XBOX*MEDIA"
	biosPorMD5 = map[string][2]string{
		"85ec9ca47d8f6807718151cbcca8b964": {"sega_101.bin", "BIOS do Saturn guardada."},
		"3240872c70984b6cbfda1586cab68dbe": {"mpr-17933.bin", "BIOS do Saturn guardada."},
		"d49c52a4102f6df7bcf8d0617ac475ed": {"xemu/mcpx_1.0.bin", "BIOS do Xbox guardada."}}
	logoGBA = []byte{0x24, 0xFF, 0xAE, 0x51}
)

func extDe(p string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(p), ".")) }

func identificar(p string) Ident {
	ext := extDe(p)
	nome := strings.ToLower(filepath.Base(p))
	f, err := os.Open(p)
	if err != nil {
		return Ident{Erro: "não pôde ser lido"}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return Ident{Erro: "está vazio"}
	}
	tam := st.Size()
	le := func(off int64, n int) []byte {
		b := make([]byte, n)
		k, _ := f.ReadAt(b, off)
		return b[:k]
	}
	tem := func(off int64, b []byte) bool { return bytes.Equal(le(off, len(b)), b) }
	txt := func(off int64, s string) bool { return tem(off, []byte(s)) }

	// 1) assinaturas dentro do arquivo: valem mais do que a extensão
	switch {
	case txt(0, "NES\x1a"), txt(0, "FDS\x1a"), txt(0, "\x01*NINTENDO-HVC*"), txt(0, "UNIF") && ext != "bin":
		return Ident{Sis: "nes"}
	case tem(0, []byte{0x80, 0x37, 0x12, 0x40}), tem(0, []byte{0x37, 0x80, 0x40, 0x12}), tem(0, []byte{0x40, 0x12, 0x37, 0x80}):
		return Ident{Sis: "n64"}
	case tem(0x104, logoGB):
		c := le(0x143, 1)
		if len(c) == 1 && (c[0]&0xC0 == 0xC0 || c[0]&0x80 != 0 && ext != "gb") {
			return Ident{Sis: "gbc"}
		}
		return Ident{Sis: "gb"}
	case tem(4, logoGBA):
		return Ident{Sis: "gba"}
	case tem(0xC0, logoGBA):
		return Ident{Sis: "nds"}
	case txt(0x100, "SEGA 32X"):
		return Ident{Erro: "é de Sega 32X, que não tem suporte"}
	case txt(0x100, "SEGA"), txt(0x101, "SEGA") && ext != "iso":
		return Ident{Sis: "md"}
	case txt(0x7FF0, "TMR SEGA"):
		return Ident{Sis: "sms"}
	case ext == "lnk" || ext == "url":
		return Ident{Erro: "é um atalho. Para jogos de PC, copie o atalho para a pasta \"novos jogos\""}
	case txt(0, "SCEUF\x00") && (strings.Contains(nome, "psp2") || strings.Contains(nome, "preinst") || strings.Contains(nome, "font")):
		alvo := "firmware.pup"
		if strings.Contains(nome, "preinst") {
			alvo = "preinst.pup"
		} else if strings.Contains(nome, "font") {
			alvo = "font.pup"
		}
		return Ident{Sis: "bios", Destino: "vita3k/" + alvo, Msg: "Sistema do PS Vita guardado."}
	case txt(0, "SCEUF\x00"):
		return Ident{Sis: "bios", Msg: "Atualização do PS3 guardada em bios. Instale-a pelo RPCS3, em Configurar."}
	case txt(0, "\x7fPKG"):
		return Ident{Erro: "é um pacote PKG. Instale-o pelo RPCS3, em Configurar (File > Install Packages)"}
	case txt(0, "\x00PBP"):
		if b := le(0x24, 4); len(b) == 4 {
			o := int64(binary.LittleEndian.Uint32(b))
			if txt(o, "PSISOIMG") || txt(o, "PSTITLEIMG") {
				return Ident{Sis: "ps1"}
			}
		}
		return Ident{Sis: "psp"}
	case txt(0, "MComprHD"):
		return Ident{Opcoes: []string{"ps1", "ps2", "psp", "saturn", "pce"}}
	case tem(0x1C, magicoGC), txt(0, "CISO") && tem(0x801C, magicoGC), (txt(0, "RVZ\x01") || txt(0, "WIA\x01")) && tem(0x48, []byte{0, 0, 0, 1}),
		tem(0, []byte{0x01, 0xC0, 0x0B, 0xB1, 0, 0, 0, 0}):
		return Ident{Sis: "gc"}
	case tem(0x18, magicoWii), txt(0, "CISO") && tem(0x8018, magicoWii), txt(0, "RVZ\x01"), txt(0, "WIA\x01"), tem(0, []byte{0x01, 0xC0, 0x0B, 0xB1}):
		return Ident{Sis: "wii"}
	case txt(0, "WBFS"), tem(0, []byte{0, 0, 0, 0x20, 'I', 's', 0, 0}):
		return Ident{Sis: "wii"}
	case txt(0x10000, magicoXbox), txt(0x18310000, magicoXbox):
		return Ident{Sis: "xbox"}
	case txt(0x100, "NCSD"), txt(0x100, "NCCH"):
		o := int64(0)
		if txt(0x100, "NCSD") {
			if b := le(0x120, 4); len(b) == 4 {
				o = int64(binary.LittleEndian.Uint32(b)) * 0x200
			}
		}
		if b := le(o+0x18F, 1); len(b) == 1 && b[0]&4 == 0 {
			return Ident{Erro: "está criptografado. O emulador de 3DS só abre cópias descriptografadas"}
		}
		return Ident{Sis: "3ds"}
	case txt(0, "CISO"), txt(0, "ZISO"):
		if c, err := abrirCSO(f); err == nil {
			if s := identDisco(c, 0); s != "" {
				return Ident{Sis: s}
			}
		}
		return Ident{Opcoes: []string{"psp", "ps2"}}
	}
	for _, o := range []int64{0, 16} { // discos da Sega, em ISO ou BIN
		switch {
		case txt(o, "SEGA SEGASATURN"):
			return Ident{Sis: "saturn", Cru: o == 16}
		case txt(o, "SEGA SEGAKATANA"):
			return Ident{Erro: extRecusa["gdi"]}
		case txt(o, "SEGADISCSYSTEM"):
			return Ident{Erro: "é de Sega CD, que não tem suporte"}
		}
	}
	// 2) BIOS
	if strings.HasPrefix(nome, "syscard") && ext == "pce" {
		return Ident{Sis: "bios", Msg: "BIOS do PC Engine guardada."}
	}
	if strings.HasPrefix(nome, "complex_4627") {
		return Ident{Sis: "bios", Destino: "xemu/Complex_4627v1.03.bin", Msg: "BIOS do Xbox guardada."}
	}
	if tam == 512 || tam == 512<<10 {
		if b, ok := biosPorMD5[fmt.Sprintf("%x", md5.Sum(le(0, int(tam))))]; ok {
			return Ident{Sis: "bios", Destino: b[0], Msg: b[1]}
		}
	}
	if tam >= 512<<10 && tam <= 8<<20 && (ext == "bin" || ext == "rom" || strings.HasPrefix(ext, "rom")) {
		b := le(0, int(tam))
		if tam == 512<<10 && bytes.Contains(b, []byte("Sony Computer Entertainment")) {
			return Ident{Sis: "bios", Msg: "BIOS do PlayStation guardada."}
		}
		if bytes.Contains(b, []byte("ROMDIR")) && bytes.Contains(b, []byte("RESET\x00")) {
			return Ident{Sis: "bios", Msg: "BIOS do PlayStation 2 guardada."}
		}
	}
	// 3) discos
	disco := ext == "iso" || ext == "bin" || ext == "img"
	if disco {
		cru := tem(0, []byte{0, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0})
		if s := identDisco(f, 0); s != "" {
			return Ident{Sis: s}
		}
		for _, d := range []int64{24, 16} {
			if s := identDisco(setoresCrus{f, d}, d); s != "" {
				return Ident{Sis: s, Cru: true}
			}
		}
		if cru {
			return Ident{Opcoes: []string{"ps1", "ps2", "saturn"}, Cru: true}
		}
	}
	// 4) extensão
	if s := extDireta[ext]; s != "" {
		return Ident{Sis: s}
	}
	if m := extRecusa[ext]; m != "" {
		return Ident{Erro: m}
	}
	if (disco || ext == "rom") && pareceSNES(le) {
		return Ident{Sis: "snes"}
	}
	if disco || ext == "rom" {
		if tam <= 64<<20 && ext != "iso" {
			return Ident{Opcoes: append(append([]string{}, opCartu...), "ps1")}
		}
		return Ident{Opcoes: opDisco}
	}
	if ext == "zso" || ext == "gz" {
		return Ident{Sis: "ps2"}
	}
	return Ident{Nada: true}
}

func pareceSNES(le func(int64, int) []byte) bool {
	for _, o := range []int64{0x7FDC, 0xFFDC, 0x7FDC + 512, 0xFFDC + 512} {
		if b := le(o, 4); len(b) == 4 {
			c, s := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:])
			if c^s == 0xFFFF && s != 0 && c != 0 {
				return true
			}
		}
	}
	return false
}

// setoresCrus mostra uma imagem de CD de 2352 bytes por setor como se tivesse 2048.
type setoresCrus struct {
	r   io.ReaderAt
	pre int64
}

func (s setoresCrus) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		o := off + int64(n)
		k := int64(len(p) - n)
		if r := 2048 - o%2048; k > r {
			k = r
		}
		m, err := s.r.ReadAt(p[n:n+int(k)], o/2048*2352+s.pre+o%2048)
		n += m
		if int64(m) < k {
			return n, err
		}
	}
	return n, nil
}

var reBoot = regexp.MustCompile(`(?i)\bBOOT(2?)\s*=`)

// identDisco lê o índice do disco (ISO 9660) e reconhece PS1, PS2, PS3 e PSP.
func identDisco(r io.ReaderAt, _ int64) string {
	pvd := make([]byte, 2048)
	if n, _ := r.ReadAt(pvd, 16*2048); n < 2048 || string(pvd[1:6]) != "CD001" {
		return ""
	}
	ini := int64(binary.LittleEndian.Uint32(pvd[158:])) * 2048
	tam := int(binary.LittleEndian.Uint32(pvd[166:]))
	if tam <= 0 || tam > 256<<10 {
		tam = 64 << 10
	}
	dir := make([]byte, tam)
	n, _ := r.ReadAt(dir, ini)
	dir = dir[:n]
	for i := 0; i+33 < len(dir); {
		l := int(dir[i])
		if l == 0 {
			i = (i/2048 + 1) * 2048
			continue
		}
		nl := int(dir[i+32])
		if i+33+nl > len(dir) {
			break
		}
		nome := strings.ToUpper(string(dir[i+33 : i+33+nl]))
		switch {
		case nome == "PSP_GAME":
			return "psp"
		case nome == "PS3_GAME", strings.HasPrefix(nome, "PS3_DISC.SFB"):
			return "ps3"
		case strings.HasPrefix(nome, "SYSTEM.CNF"):
			b := make([]byte, 512)
			k, _ := r.ReadAt(b, int64(binary.LittleEndian.Uint32(dir[i+2:]))*2048)
			if m := reBoot.FindStringSubmatch(string(b[:k])); m != nil {
				if m[1] == "2" {
					return "ps2"
				}
				return "ps1"
			}
		case strings.HasPrefix(nome, "PSX.EXE"):
			return "ps1"
		}
		i += l
	}
	if strings.HasPrefix(string(pvd[8:40]), "PLAYSTATION") {
		return "ps1"
	}
	return ""
}

// cso lê o começo de imagens compactadas CSO, o bastante para identificar o disco.
type cso struct {
	r      io.ReaderAt
	bloco  int64
	alinha uint
	total  int64
}

func abrirCSO(r io.ReaderAt) (io.ReaderAt, error) {
	h := make([]byte, 24)
	if n, _ := r.ReadAt(h, 0); n < 24 || string(h[:4]) != "CISO" {
		return nil, errors.New("não é CSO")
	}
	c := cso{r, int64(binary.LittleEndian.Uint32(h[16:])), uint(h[21]), int64(binary.LittleEndian.Uint64(h[8:]))}
	if c.bloco < 512 || c.bloco > 1<<20 || c.alinha > 16 || h[20] > 1 {
		return nil, errors.New("CSO fora do padrão")
	}
	return c, nil
}

func (c cso) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		o := off + int64(n)
		if o >= c.total {
			return n, io.EOF
		}
		ix := make([]byte, 8)
		if k, err := c.r.ReadAt(ix, 24+o/c.bloco*4); k < 8 {
			return n, err
		}
		a, b := binary.LittleEndian.Uint32(ix), binary.LittleEndian.Uint32(ix[4:])
		ini, fim := int64(a&0x7FFFFFFF)<<c.alinha, int64(b&0x7FFFFFFF)<<c.alinha
		if fim <= ini || fim-ini > c.bloco*2+65536 {
			return n, errors.New("CSO danificado")
		}
		buf := make([]byte, fim-ini)
		k, _ := c.r.ReadAt(buf, ini)
		buf = buf[:k]
		if a&0x80000000 == 0 {
			var err error
			if buf, err = io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(buf)), c.bloco)); err != nil && len(buf) == 0 {
				return n, err
			}
		}
		if o%c.bloco >= int64(len(buf)) {
			return n, io.ErrUnexpectedEOF
		}
		n += copy(p[n:], buf[o%c.bloco:])
	}
	return n, nil
}
