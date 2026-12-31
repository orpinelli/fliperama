package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func poe(t *testing.T, p string, b []byte) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
func com(tam int, partes ...any) []byte {
	b := make([]byte, tam)
	for i := 0; i < len(partes); i += 2 {
		copy(b[partes[i].(int):], partes[i+1].(string))
	}
	return b
}
func rec(nome string, setor, tam int) []byte {
	l := 33 + len(nome)
	l += l % 2
	b := make([]byte, l)
	b[0] = byte(l)
	binary.LittleEndian.PutUint32(b[2:], uint32(setor))
	binary.LittleEndian.PutUint32(b[10:], uint32(tam))
	b[32] = byte(len(nome))
	copy(b[33:], nome)
	return b
}
func iso(cnf string, extras ...string) []byte {
	b := make([]byte, 30*2048)
	p := b[16*2048:]
	copy(p, "\x01CD001")
	copy(p[156:], rec("\x00", 20, 2048))
	d := append(rec("\x00", 20, 2048), rec("\x01", 20, 2048)...)
	for _, e := range extras {
		d = append(d, rec(e, 25, 10)...)
	}
	if cnf != "" {
		d = append(d, rec("SYSTEM.CNF;1", 22, len(cnf))...)
	}
	copy(b[20*2048:], d)
	copy(b[22*2048:], cnf)
	return b
}
func crua(i []byte) []byte {
	var o []byte
	for s := 0; s*2048 < len(i); s++ {
		q := make([]byte, 2352)
		copy(q, "\x00\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\x00")
		copy(q[24:], i[s*2048:(s+1)*2048])
		o = append(o, q...)
	}
	return o
}
func csoDe(i []byte) []byte {
	n := len(i) / 2048
	h := make([]byte, 24+(n+1)*4)
	copy(h, "CISO")
	binary.LittleEndian.PutUint64(h[8:], uint64(len(i)))
	binary.LittleEndian.PutUint32(h[16:], 2048)
	h[20] = 1
	o := h
	for k := 0; k < n; k++ {
		binary.LittleEndian.PutUint32(o[24+k*4:], uint32(len(o)))
		var z bytes.Buffer
		w, _ := flate.NewWriter(&z, 9)
		w.Write(i[k*2048 : (k+1)*2048])
		w.Close()
		o = append(o, z.Bytes()...)
	}
	binary.LittleEndian.PutUint32(o[24+n*4:], uint32(len(o)))
	return o
}
func zipa(t *testing.T, m map[string][]byte) []byte {
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	for n, b := range m {
		f, _ := w.Create(n)
		f.Write(b)
	}
	w.Close()
	return z.Bytes()
}

const gb = "\xCE\xED\x66\x66\xCC\x0D"

func TestIdentificar(t *testing.T) {
	d := t.TempDir()
	ps1, ps2 := iso("BOOT = cdrom:\\SLUS_1;1\r\n"), iso("BOOT2 = cdrom0:\\SLUS_2;1\r\n")
	snes := com(0x10000, 0x7FDC, "\x34\x12\xcb\xed")
	for _, c := range []struct {
		n string
		b []byte
		s string
	}{
		{"a.gb", com(0x8000, 0x104, gb), "gb"}, {"pokemon.bin", com(0x8000, 0x104, gb), "gb"}, {"b.gbc", com(0x8000, 0x104, gb, 0x143, "\x80"), "gbc"}, {"yellow.gb", com(0x8000, 0x104, gb, 0x143, "\x80"), "gb"},
		{"crystal.gb", com(0x8000, 0x104, gb, 0x143, "\xC0"), "gbc"}, {"c.gba", com(1000, 4, "\x24\xff\xae\x51"), "gba"}, {"d.nds", com(1000, 0xC0, "\x24\xff\xae\x51"), "nds"},
		{"e.nes", com(1000, 0, "NES\x1a"), "nes"}, {"f.sfc", com(1000), "snes"}, {"f2.bin", snes, "snes"}, {"g.v64", com(1000, 0, "\x37\x80\x40\x12"), "n64"}, {"h.md", com(1000, 0x100, "SEGA MEGA DRIVE"), "md"},
		{"h.bin", com(1000, 0x100, "SEGA GENESIS"), "md"}, {"i.gg", com(1000), "sms"}, {"j.iso", ps1, "ps1"}, {"k.iso", ps2, "ps2"}, {"l.bin", crua(ps1), "ps1"}, {"m.bin", crua(ps2), "ps2"},
		{"n.iso", iso("", "PSP_GAME"), "psp"}, {"o.iso", iso("", "PS3_GAME"), "ps3"}, {"p.cso", csoDe(iso("", "PSP_GAME")), "psp"}, {"q.cso", csoDe(ps2), "ps2"},
		{"r.pbp", com(1000, 0, "\x00PBP", 0x24, "\x40\x01", 0x140, "PSISOIMG"), "ps1"}, {"s.pbp", com(1000, 0, "\x00PBP"), "psp"},
		{"gc.iso", com(1000, 0x1C, "\xC2\x33\x9F\x3D"), "gc"}, {"gc.rvz", com(1000, 0, "RVZ\x01", 0x48, "\x00\x00\x00\x01"), "gc"}, {"gc.gcz", com(1000, 0, "\x01\xC0\x0B\xB1"), "gc"}, {"gc.ciso", com(0x9000, 0, "CISO", 0x801C, "\xC2\x33\x9F\x3D"), "gc"},
		{"scph.bin", com(512<<10, 5000, "Sony Computer Entertainment Inc."), "bios"},
	} {
		p := filepath.Join(d, c.n)
		poe(t, p, c.b)
		if r := identificar(p); r.Sis != c.s {
			t.Errorf("%s: %+v, esperava %s", c.n, r, c.s)
		}
	}
	for _, n := range []string{"README.md", "capa.jpg", "leia.txt"} {
		p := filepath.Join(d, n)
		poe(t, p, []byte("oi"))
		if r := identificar(p); !r.Nada {
			t.Errorf("%s devia ser ignorado: %+v", n, r)
		}
	}
	for _, n := range []string{"x.xci", "x.exe", "x.rvz"} {
		p := filepath.Join(d, n)
		poe(t, p, []byte("oi"))
		if r := identificar(p); r.Erro == "" {
			t.Errorf("%s devia ser recusado", n)
		}
	}
	for n, s := range map[string]struct {
		b []byte
		s string
	}{"w.iso": {com(1000, 0x18, "\x5D\x1C\x9E\xA3"), "wii"}, "w.rvz": {com(1000, 0, "RVZ\x01", 0x48, "\x00\x00\x00\x02"), "wii"}, "w.wbfs": {com(1000, 0, "WBFS"), "wii"},
		"x.iso": {com(0x11000, 0x10000, "MICROSOFT*XBOX*MEDIA"), "xbox"}, "s.bin": {com(5000, 16, "SEGA SEGASATURN "), "saturn"}, "t.pce": {com(1000), "pce"}, "u.wsc": {com(1000), "ws"},
		"d.3ds": {com(0x5000, 0x100, "NCSD", 0x120, "\x20", 0x4000+0x18F, "\x04"), "3ds"}, "v.vpk": {[]byte("PK"), "vita"}, "y.wua": {com(10), "wiiu"},
		"PSP2UPDAT.PUP": {[]byte("SCEUF\x00x"), "bios"}, "PS3UPDAT.PUP": {[]byte("SCEUF\x00x"), "bios"}} {
		p := filepath.Join(d, n)
		poe(t, p, s.b)
		if r := identificar(p); r.Sis != s.s {
			t.Errorf("%s: %+v", n, r)
		}
	}
	for n, b := range map[string][]byte{"cripto.3ds": com(0x5000, 0x100, "NCSD", 0x120, "\x20"), "a.lnk": []byte("L")} {
		p := filepath.Join(d, n)
		poe(t, p, b)
		if r := identificar(p); r.Erro == "" {
			t.Errorf("%s: %+v", n, r)
		}
	}
	p := filepath.Join(d, "zz.chd")
	poe(t, p, []byte("MComprHD......"))
	if r := identificar(p); len(r.Opcoes) == 0 {
		t.Error("chd devia perguntar")
	}
}

func appTeste(t *testing.T) *App {
	a, err := novoApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.logf.Close() })
	return a
}
func (a *App) nomes() string {
	var l []string
	for _, j := range a.estado().Jogos {
		l = append(l, j.ID)
	}
	return strings.Join(l, " | ")
}

func TestImportar(t *testing.T) {
	a := appTeste(t)
	d := filepath.Join(a.dirReceber(), "uteste")
	o := filepath.Join(d, "orig")
	ps1 := crua(iso("BOOT = cdrom:\\SLUS_1;1\r\n"))
	cue := func(n string) []byte { return []byte("FILE \"" + n + "\" BINARY\r\n TRACK 01 MODE2/2352\r\n") }
	poe(t, filepath.Join(o, "Pokemon Red (USA).zip"), zipa(t, map[string][]byte{"Pokemon Red (USA).gb": com(0x8000, 0x104, gb), "leia.txt": []byte("x"), "../../fora.gb": com(0x8000, 0x104, gb)}))
	poe(t, filepath.Join(o, "FF (Disc 1).cue"), cue("FF (Disc 1).bin"))
	poe(t, filepath.Join(o, "FF (Disc 1).bin"), ps1)
	poe(t, filepath.Join(o, "sub", "FF (Disc 2).cue"), cue("FF (Disc 2).bin"))
	poe(t, filepath.Join(o, "sub", "FF (Disc 2).bin"), ps1)
	poe(t, filepath.Join(o, "Solto.bin"), ps1)
	poe(t, filepath.Join(o, "Falta.cue"), cue("nada.bin"))
	poe(t, filepath.Join(o, "Meu PS3", "PS3_GAME", "USRDIR", "EBOOT.BIN"), []byte("x"))
	poe(t, filepath.Join(o, "Meu PS3", "PS3_GAME", "PARAM.SFO"), []byte("x"))
	poe(t, filepath.Join(o, "Duvida.chd"), []byte("MComprHD"))
	a.importar(&sessao{dir: d})
	for _, q := range []string{"ps1/FF.m3u", "ps1/Solto/Solto.cue", "ps3/Meu PS3/PS3_GAME/USRDIR/EBOOT.BIN", "gb/Pokemon Red (USA).gb", "gb/fora.gb"} {
		if !strings.Contains(a.nomes(), q) {
			t.Errorf("faltou %s em %s", q, a.nomes())
		}
	}
	if strings.Contains(a.nomes(), "Disc 1") {
		t.Error("disco 1 devia estar escondido: " + a.nomes())
	}
	var id string
	erros := 0
	for _, r := range a.imp.Itens {
		if r.Estado == "escolher" {
			id = r.ID
		}
		if r.Estado == "erro" {
			erros++
		}
	}
	if erros != 1 {
		t.Errorf("erros=%d %+v", erros, a.imp.Itens)
	}
	if a.escolher(id, "gb") == nil {
		t.Error("opção inválida aceita")
	}
	if err := a.escolher(id, "ps2"); err != nil || !strings.Contains(a.nomes(), "ps2/Duvida.chd") {
		t.Errorf("escolha: %v %s", err, a.nomes())
	}
	if _, err := os.Stat(d); err == nil {
		t.Error("sessão não foi limpa")
	}
	// de novo: repetido
	poe(t, filepath.Join(o, "Pokemon Red (USA).gb"), com(0x8000, 0x104, gb))
	poe(t, filepath.Join(o, "FF (Disc 1).bin"), ps1)
	antes := a.nomes()
	a.importar(&sessao{dir: d})
	if a.imp.Itens[0].Estado != "repetido" || a.imp.Itens[1].Estado != "repetido" || a.nomes() != antes {
		t.Errorf("%+v %s", a.imp.Itens[:2], a.nomes())
	}
}

func TestCompactadoComNomeTrocado(t *testing.T) {
	d := t.TempDir()
	for n, c := range map[string][2]string{"a.zip": {"7z\xbc\xaf\x27\x1cxx", "7z"}, "b.zip": {"PK\x03\x04xx", "zip"}, "c.zip": {"Rar!\x1a\x07", "rar"}, "d.iso": {"PK\x03\x04xx", ""}} {
		p := filepath.Join(d, n)
		poe(t, p, []byte(c[0]))
		if g := tipoCompactado(p); g != c[1] {
			t.Errorf("%s: %q", n, g)
		}
	}
}

func TestPastaNovos(t *testing.T) {
	a := appTeste(t)
	n := filepath.Join(a.base, pastaNovos)
	poe(t, filepath.Join(n, "Zelda.zip"), zipa(t, map[string][]byte{"Zelda.gb": com(0x8000, 0x104, gb)}))
	poe(t, filepath.Join(n, "foto.jpg"), []byte("x"))
	poe(t, filepath.Join(n, "Mario.nes"), com(100, 0, "NES\x1a"))
	poe(t, filepath.Join(n, "Ocarina Recomp.lnk"), []byte("L"))
	poe(t, filepath.Join(n, "ruim.zip"), zipa(t, map[string][]byte{"virus.lnk": []byte("L")}))
	go a.vigiar(20 * time.Millisecond)
	for i := 0; i < 100 && !(strings.Contains(a.nomes(), "Mario") && strings.Contains(a.nomes(), "Zelda")); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	for _, p := range []string{pastaFeito + "/Zelda.zip", pastaRuim + "/foto.jpg"} {
		if _, err := os.Stat(filepath.Join(n, p)); err != nil {
			t.Error(err)
		}
	}
	if s := a.nomes(); !strings.Contains(s, "pc/Ocarina Recomp.lnk") || strings.Contains(s, "virus") {
		t.Error(s)
	}
	// queda no meio: volta para a entrada
	poe(t, filepath.Join(a.dirReceber(), "e1", "orig", "Metroid.nes"), []byte("x"))
	b, _ := novoApp(a.base)
	defer b.logf.Close()
	if _, err := os.Stat(filepath.Join(b.base, pastaNovos, "Metroid.nes")); err != nil {
		t.Error(err)
	}
}
