package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// O mapa do Pokémon HeartGold fica sempre visível acima da tela de baixo, com os Pokémon que podem
// aparecer em volta do jogador. O desenho, os nomes, as cidades e os ícones saem da ROM do próprio usuário, na hora de abrir o jogo; o núcleo de DS lê este
// arquivo, marca a posição do jogador e destaca as cartas 2 e 3 do Vira-Voltorb (render/gamemap.cpp, em nucleos/melonds-ds.patch).

const arquivoMapa = "fliperama-mapa.bin"

func (a *App) prepararMapa(rom string) {
	dest := filepath.Join(a.base, "bios", arquivoMapa)
	os.Remove(dest)
	b, err := mapaDaROM(rom)
	if err == nil && b != nil {
		os.MkdirAll(filepath.Dir(dest), 0o755)
		err = os.WriteFile(dest, b, 0o644)
	}
	if err != nil { // sem o mapa, o jogo abre do mesmo jeito
		a.log("mapa: %v", err)
	}
}

type romDS struct {
	f       io.ReaderAt
	fat     []byte
	tabela  []byte // sobreposições do ARM9
	nomes   []byte
	tamanho int64
	arm9    uint32 // programa principal
	tamArm9 uint32
}

func (r *romDS) ler(pos, n uint32) ([]byte, error) {
	if int64(pos)+int64(n) > r.tamanho {
		return nil, errors.New("ROM incompleta")
	}
	b := make([]byte, n)
	_, err := r.f.ReadAt(b, int64(pos))
	return b, err
}

func (r *romDS) arquivo(id int) ([]byte, error) {
	if id < 0 || id*8+8 > len(r.fat) {
		return nil, errors.New("arquivo inexistente na ROM")
	}
	i, f := le32(r.fat, id*8), le32(r.fat, id*8+4)
	if f < i {
		return nil, errors.New("tabela de arquivos inválida")
	}
	return r.ler(i, f-i)
}

// achar encontra um arquivo pelo caminho, como "a/1/4/4".
func (r *romDS) achar(partes ...string) ([]byte, error) {
	pasta := 0
	for n, nome := range partes {
		p, id := int(le32(r.nomes, pasta*8)), int(binary.LittleEndian.Uint16(r.nomes[pasta*8+4:]))
		prox := -1
		for r.nomes[p] != 0 {
			c := r.nomes[p]
			l := int(c & 127)
			igual := string(r.nomes[p+1:p+1+l]) == nome
			p += 1 + l
			if c&128 != 0 {
				if igual && n < len(partes)-1 {
					prox = int(binary.LittleEndian.Uint16(r.nomes[p:])) & 0xFFF
				}
				p += 2
			} else {
				if igual && n == len(partes)-1 {
					return r.arquivo(id)
				}
				id++
			}
		}
		if prox < 0 {
			break
		}
		pasta = prox
	}
	return nil, errors.New("arquivo não encontrado na ROM")
}

func le32(b []byte, p int) uint32 { return binary.LittleEndian.Uint32(b[p:]) }
func le16(b []byte, p int) uint16 { return binary.LittleEndian.Uint16(b[p:]) }

func narc(b []byte, n int) ([]byte, error) {
	if len(b) < 28 || string(b[:4]) != "NARC" || n >= int(le32(b, 24)) {
		return nil, errors.New("pacote inválido")
	}
	dados := 16 + int(le32(b, 20))
	dados += int(le32(b, dados+4)) + 8
	return b[dados+int(le32(b, 28+n*8)) : dados+int(le32(b, 32+n*8))], nil
}

// expandir desfaz a compactação dos programas de DS, que vai do fim para o começo.
func expandir(b []byte) ([]byte, error) {
	n := len(b)
	if n < 8 {
		return nil, errors.New("programa inválido")
	}
	mais, info := int(le32(b, n-4)), le32(b, n-8)
	if mais == 0 {
		return b, nil
	}
	fim, cab := int(info&0xFFFFFF), int(info>>24)
	if fim > n || cab > fim {
		return nil, errors.New("programa inválido")
	}
	o := make([]byte, n+mais)
	copy(o, b)
	s, d, ate := n-cab, len(o), n-fim
	for s > ate {
		s--
		marcas := o[s]
		for i := 0; i < 8 && s > ate; i, marcas = i+1, marcas<<1 {
			if marcas&128 == 0 {
				s, d = s-1, d-1
				o[d] = o[s]
				continue
			}
			s -= 2
			v := int(o[s+1])<<8 | int(o[s])
			for k := v>>12 + 3; k > 0; k-- {
				d--
				o[d] = o[d+v&0xFFF+3]
			}
		}
	}
	return o, nil
}

// mapaDaROM monta o arquivo do mapa. Devolve nil se o jogo não for um que ele conhece.
func mapaDaROM(caminho string) (saida []byte, err error) {
	defer func() { // uma ROM alterada pode ter qualquer coisa no lugar das tabelas
		if e := recover(); e != nil {
			saida, err = nil, fmt.Errorf("ROM fora do esperado: %v", e)
		}
	}()
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r := &romDS{f: f, tamanho: i.Size()}
	cab, err := r.ler(0, 0x200)
	if err != nil || string(cab[12:16]) != "IPKE" { // HeartGold, base americana (a da tradução)
		return nil, nil
	}
	r.arm9, r.tamArm9 = le32(cab, 0x20), le32(cab, 0x2C)
	if r.nomes, err = r.ler(le32(cab, 0x40), le32(cab, 0x44)); err != nil {
		return nil, err
	}
	if r.fat, err = r.ler(le32(cab, 0x48), le32(cab, 0x4C)); err != nil {
		return nil, err
	}
	if r.tabela, err = r.ler(le32(cab, 0x50), le32(cab, 0x54)); err != nil {
		return nil, err
	}

	// desenho do mapa: ladrilhos, posições e cores
	pacote, err := r.achar("a", "1", "4", "4")
	if err != nil {
		return nil, err
	}
	var p [3][]byte
	for k, n := range []int{10, 11, 20} {
		if p[k], err = narc(pacote, n); err != nil {
			return nil, err
		}
	}
	if le16(p[1], 0x18) != 512 || le16(p[1], 0x1A) != 512 || le32(p[0], 0x1C) != 4 {
		return nil, errors.New("mapa em formato desconhecido")
	}
	cores := p[2][0x18+le32(p[2], 0x24):]
	img := make([]byte, 512*512*4)
	for c := 0; c < 64*64; c++ {
		e := int(le16(p[1], 0x24+c*2))
		for k := 0; k < 64; k++ {
			q := k
			if e&0x400 != 0 {
				q ^= 7
			}
			if e&0x800 != 0 {
				q ^= 56
			}
			x, y := c%64*8+k%8, c/64*8+k/8
			binary.LittleEndian.PutUint32(img[(y*512+x)*4:], cor15(le16(cores, int(p[0][0x30+(e&1023)*64+q])*2)))
		}
	}

	// cidades e lugares: tabelas do programa do Pokégear
	const sobreposicao, cidades, nCidades, lugares, nLugares = 101, 0x021F79B4, 27, 0x021F7372, 100
	linha := r.tabela[sobreposicao*32:]
	prog, err := r.arquivo(int(le32(linha, 24)))
	if err != nil {
		return nil, err
	}
	if linha[31]&1 != 0 {
		if prog, err = expandir(prog); err != nil {
			return nil, err
		}
	}
	base := int(le32(linha, 4))
	tabCidades, tabLugares := prog[cidades-base:][:nCidades*14], prog[lugares-base:][:nLugares*16]
	if le16(tabCidades, 14*11) != 60 { // a 12ª cidade é New Bark
		return nil, errors.New("tabela de cidades fora do lugar")
	}

	nomes, letras, relogio, desRelogio, err := nomesDosLugares(r)
	if err != nil {
		return nil, err
	}

	icones, coresIcones, err := iconesDosPokemon(r)
	if err != nil {
		return nil, err
	}

	const tamCab = 80
	pos := uint32(tamCab)
	secao := func(n int) uint32 { x := pos; pos += uint32(n+3) &^ 3; return x }
	atlas, pc, pl, pn := secao(len(img)), secao(len(tabCidades)), secao(len(tabLugares)), secao(len(nomes)+len(letras))
	pic, pi, pr := secao(len(coresIcones)), secao(len(icones)), secao(len(relogio)+len(desRelogio))
	for k := 0; k < len(relogio); k += 8 {
		binary.LittleEndian.PutUint32(relogio[k:], le32(relogio, k)+pr+uint32(len(relogio)))
	}
	for k := 0; k < 256; k++ {
		binary.LittleEndian.PutUint32(nomes[k*8:], le32(nomes, k*8)+pn+uint32(len(nomes)))
	}
	var s bytes.Buffer
	s.WriteString("FLMAPA05IPKE")
	for _, v := range []uint32{0x021D4158, 0x021D2228, 0x020F6BE0, 540, atlas, pc, nCidades, pl, nLugares, pn, 0x020FCA74, 0x021D1068, pic, pi, uint32(len(icones) / 1024), 0x021E8361, pr} {
		binary.Write(&s, binary.LittleEndian, v)
	}
	for _, x := range [][]byte{img, tabCidades, tabLugares, append(nomes, letras...), coresIcones, icones, append(relogio, desRelogio...)} {
		s.Write(x)
		for s.Len()&3 != 0 {
			s.WriteByte(0)
		}
	}
	return s.Bytes(), nil
}

// iconesDosPokemon separa as figuras de 32x32 que o jogo usa no depósito, um byte por ponto e
// zero onde é transparente, na ordem da Pokédex Nacional.
func iconesDosPokemon(r *romDS) (icones, cores []byte, err error) {
	pacote, err := r.achar("a", "0", "2", "0")
	if err != nil {
		return nil, nil, err
	}
	paleta, err := narc(pacote, 0)
	if err != nil {
		return nil, nil, err
	}
	tabela, err := r.paletasDosIcones()
	if err != nil {
		return nil, nil, err
	}
	cores = make([]byte, 256*4)
	bruta := paleta[0x18+le32(paleta, 0x24):]
	for k := 0; k < 256 && k*2+2 <= len(bruta); k++ {
		binary.LittleEndian.PutUint32(cores[k*4:], cor15(le16(bruta, k*2)))
	}
	const especies = 494
	icones = make([]byte, especies*32*32)
	for e := 1; e < especies; e++ {
		des, err := narc(pacote, e+7)
		if err != nil {
			return nil, nil, err
		}
		for p := 0; p < 32*32; p++ {
			x, y := p%32, p/32
			b := des[0x30+(y/8*4+x/8)*32+y%8*4+x%8/2] >> (x % 2 * 4) & 15
			if b != 0 {
				icones[e*1024+p] = tabela[e]&15<<4 | b
			}
		}
	}
	return icones, cores, nil
}

// paletasDosIcones diz qual conjunto de cores cada Pokémon usa; fica no programa principal.
func (r *romDS) paletasDosIcones() ([]byte, error) {
	const inicio, tabela, n = 0x02000000, 0x020FFC10, 0x220
	prog, err := r.ler(r.arm9, r.tamArm9)
	if err == nil {
		prog, err = expandir(prog)
	}
	if err != nil {
		return nil, err
	}
	t := prog[tabela-inicio:][:n]
	if !bytes.Equal(t[:10], []byte{0, 1, 1, 1, 0, 0, 0, 0, 2, 2}) {
		return nil, errors.New("tabela de cores fora do lugar")
	}
	return t, nil
}

// cor15 converte a cor do DS, com cinco bits por canal.
func cor15(c uint16) uint32 {
	v := func(s uint) uint32 { return (uint32(c) >> s & 31) * 255 / 31 }
	return 0xFF000000 | v(0)<<16 | v(5)<<8 | v(10)
}

// nomesDosLugares desenha cada nome com a fonte do jogo, um byte por ponto e 16 linhas; e também o
// que o relógio usa: os dez algarismos, os dois-pontos e os dias da semana, a partir de domingo.
func nomesDosLugares(r *romDS) (tabela, letras, relogio, desRelogio []byte, err error) {
	textos, err := r.achar("a", "0", "2", "7")
	if err == nil {
		textos, err = narc(textos, 279)
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	fonte, err := r.achar("a", "0", "1", "6")
	if err == nil {
		fonte, err = narc(fonte, 0)
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	larguras, qtd := int(le32(fonte, 4)), int(le32(fonte, 8))
	desenhar := func(g []int, larg int) []byte {
		des := make([]byte, larg*16)
		px := 0
		for _, c := range g {
			w := int(fonte[larguras+c])
			for y := 0; y < 16; y++ {
				for x := 0; x < w && x < 16; x++ {
					// quatro ladrilhos de 8x8, dois bits por ponto; a sombra (2) fica de fora
					o := 16 + c*64 + (y/8*2+x/8)*16 + y%8*2
					if le16(fonte, o)>>(14-2*(x%8))&3 == 1 {
						des[y*larg+px+x] = 1
					}
				}
			}
			px += w
		}
		return des
	}
	tabela = make([]byte, 256*8)
	n, chave := int(le16(textos, 0)), uint32(le16(textos, 2))
	for t := 0; t < n && t < 256; t++ {
		k := chave * 0x2FD * uint32(t+1) & 0xFFFF
		k |= k << 16
		ini, tam := le32(textos, 4+t*8)^k, le32(textos, 8+t*8)^k
		x := uint16(0x91BD3 * uint32(t+1))
		var g []int
		larg := 0
		for j := 0; j < int(tam); j++ {
			c := le16(textos, int(ini)+j*2) ^ x
			x += 0x493D
			if c == 0xFFFF {
				break
			}
			if c == 0 || int(c) > qtd {
				continue
			}
			g = append(g, int(c)-1)
			larg += int(fonte[larguras+int(c)-1])
		}
		if larg > 240 {
			continue
		}
		des := desenhar(g, larg)
		binary.LittleEndian.PutUint32(tabela[t*8:], uint32(len(letras)))
		binary.LittleEndian.PutUint32(tabela[t*8+4:], uint32(larg))
		letras = append(letras, des...)
	}
	const zero, maiuscula, minuscula, doisPontos, aAgudo = 0x121, 0x12B, 0x145, 0x1C4, 0x180
	codigo := func(c rune) int {
		switch {
		case c >= '0' && c <= '9':
			return zero + int(c-'0')
		case c >= 'A' && c <= 'Z':
			return maiuscula + int(c-'A')
		case c == 'á':
			return aAgudo
		case c == ' ':
			return 0x1DE
		case c == ':':
			return doisPontos
		}
		return minuscula + int(c-'a')
	}
	sinais := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", ":", "Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb", "Bot ligado", "Bot desligado"}
	for _, t := range sinais {
		var g []int
		larg := 0
		for _, c := range t {
			g = append(g, codigo(c)-1)
			larg += int(fonte[larguras+codigo(c)-1])
		}
		relogio = binary.LittleEndian.AppendUint32(relogio, uint32(len(desRelogio)))
		relogio = binary.LittleEndian.AppendUint32(relogio, uint32(larg))
		desRelogio = append(desRelogio, desenhar(g, larg)...)
	}
	return tabela, letras, relogio, desRelogio, nil
}
