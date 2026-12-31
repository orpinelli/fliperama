package main

import (
	"errors"
	"math"
	"strings"
)

// O cenário do Pokémon HeartGold é em 3D. Aqui ele é desenhado visto de cima e um pouco de frente,
// como o jogo mostra, a partir da ROM do próprio usuário: cada bloco de 32x32 passos tem um modelo do
// terreno e uma lista de construções. Os formatos são os do Nintendo DS (NSBMD e NSBTX).

// dic lê as listas com nome desses formatos: nomes e a posição dos dados de cada um.
func dic(b []byte, p int) (nomes []string, dados []int) {
	n := int(b[p+1])
	e := p + int(le16(b, p+6))
	tam, desNomes := int(le16(b, e)), e+int(le16(b, e+2))
	for i := 0; i < n; i++ {
		nomes = append(nomes, strings.TrimRight(string(b[desNomes+i*16:desNomes+i*16+16]), "\x00"))
		dados = append(dados, e+4+i*tam)
	}
	return
}

// texturas de um pacote NSBTX ou da parte TEX0 de um modelo.
type texturas struct {
	b       []byte // a partir de TEX0
	tex     map[string]uint32
	paletas map[string]int
	prontas map[string]*imagem
}

type imagem struct {
	l, a  int
	cor   []uint32 // ARGB
	vazia bool     // tem pontos transparentes
}

func lerTexturas(b []byte) (*texturas, error) {
	i := strings.Index(string(b), "TEX0")
	if i < 0 {
		return nil, errors.New("sem texturas")
	}
	b = b[i:]
	t := &texturas{b: b, tex: map[string]uint32{}, paletas: map[string]int{}, prontas: map[string]*imagem{}}
	nomes, dados := dic(b, int(le16(b, 0x0E)))
	for k, n := range nomes {
		t.tex[n] = le32(b, dados[k])
	}
	nomes, dados = dic(b, int(le32(b, 0x34)))
	for k, n := range nomes {
		t.paletas[n] = int(le16(b, dados[k])) * 8
	}
	return t, nil
}

func (t *texturas) imagem(tex, pal string) *imagem {
	chave := tex + "\x00" + pal
	if m, ok := t.prontas[chave]; ok {
		return m
	}
	t.prontas[chave] = nil
	par, ok := t.tex[tex]
	pi, tem := t.paletas[pal]
	formato := par >> 26 & 7
	if !ok || formato == 0 || !tem && formato != 7 {
		return nil
	}
	l, a := 8<<(par>>20&7), 8<<(par>>23&7)
	m := &imagem{l: l, a: a, cor: make([]uint32, l*a)}
	b := t.b
	p := int(le32(b, 0x14)) + int(par&0xFFFF)*8
	cores := int(le32(b, 0x38)) + pi
	pal15 := func(i int) uint32 {
		if q := cores + i*2; q+2 <= len(b) {
			return cor15(le16(b, q))
		}
		return 0xFF000000
	}
	zero := par>>29&1 != 0 // a primeira cor é transparente
	por := func(i, bits int) int {
		return int(b[p+i*bits/8]) >> (i * bits % 8) & (1<<bits - 1)
	}
	for i := range m.cor {
		switch formato {
		case 1: // A3I5
			v := int(b[p+i])
			m.cor[i] = pal15(v&31)&0xFFFFFF | uint32(v>>5*255/7)<<24
		case 6: // A5I3
			v := int(b[p+i])
			m.cor[i] = pal15(v&7)&0xFFFFFF | uint32(v>>3*255/31)<<24
		case 2, 3, 4:
			v := por(i, 1<<(formato-1))
			if v != 0 || !zero {
				m.cor[i] = pal15(v)
			}
		case 7:
			if v := le16(b, p+i*2); v&0x8000 != 0 {
				m.cor[i] = cor15(v)
			}
		}
	}
	if formato == 5 { // blocos de 4x4
		q := int(le32(b, 0x24)) + int(par&0xFFFF)*8
		ind := int(le32(b, 0x28)) + int(par&0xFFFF)*4
		mistura := func(x, y uint32, k, d uint32) uint32 {
			var r uint32 = 0xFF000000
			for s := 0; s < 24; s += 8 {
				r |= ((x>>s&255)*k + (y>>s&255)*(d-k)) / d << s
			}
			return r
		}
		for bl := 0; bl < l*a/16; bl++ {
			pts, inf := le32(b, q+bl*4), int(le16(b, ind+bl*2))
			o := inf & 0x3FFF * 2
			var c [4]uint32
			c[0], c[1] = pal15(o), pal15(o+1)
			switch inf >> 14 {
			case 0:
				c[2] = pal15(o + 2)
			case 1:
				c[2] = mistura(c[0], c[1], 1, 2)
			case 2:
				c[2], c[3] = pal15(o+2), pal15(o+3)
			case 3:
				c[2], c[3] = mistura(c[0], c[1], 5, 8), mistura(c[0], c[1], 3, 8)
			}
			for k := 0; k < 16; k++ {
				x, y := bl%(l/4)*4+k%4, bl/(l/4)*4+k/4
				m.cor[y*l+x] = c[pts>>(2*k)&3]
			}
		}
	}
	for _, c := range m.cor {
		m.vazia = m.vazia || c>>24 < 255
	}
	t.prontas[chave] = m
	return m
}

// matriz 4x3, por linhas: x' = m[0]x + m[1]y + m[2]z + m[3]
type matriz [12]float64

var identidade = matriz{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}

func (a matriz) vezes(b matriz) (r matriz) {
	for i := 0; i < 3; i++ {
		for j := 0; j < 4; j++ {
			r[i*4+j] = a[i*4]*b[j] + a[i*4+1]*b[4+j] + a[i*4+2]*b[8+j]
		}
		r[i*4+3] += a[i*4+3]
	}
	return
}

func (a matriz) em(x, y, z float64) (float64, float64, float64) {
	return a[0]*x + a[1]*y + a[2]*z + a[3], a[4]*x + a[5]*y + a[6]*z + a[7], a[8]*x + a[9]*y + a[10]*z + a[11]
}

type vertice struct {
	x, y, z    float64 // no mundo, em passos
	s, t       float64 // na textura, em pontos
	r, g, b, a float64
}

type triangulo struct {
	v          [3]vertice
	img        *imagem
	repS, repT int // 0 estica a borda, 1 repete, 2 repete espelhando
}

type material struct {
	img        *imagem
	repS, repT int
	cor        [3]float64
	alfa       float64
	escS, escT float64
	desS, desT float64
	luzes      uint32
	face       uint32
}

func fx(v uint32) float64   { return float64(int32(v)) / 4096 }
func fx16(v uint16) float64 { return float64(int16(v)) / 4096 }
func rgb15(v uint32) [3]float64 {
	return [3]float64{float64(v&31) / 31, float64(v>>5&31) / 31, float64(v>>10&31) / 31}
}

// lerModelo devolve os triângulos do primeiro modelo do arquivo, nas unidades dele.
func lerModelo(b []byte, t *texturas) ([]triangulo, error) {
	if len(b) < 0x20 || string(b[:4]) != "BMD0" {
		return nil, errors.New("modelo inválido")
	}
	if le16(b, 14) > 1 { // o modelo traz as próprias texturas
		if x, err := lerTexturas(b[le32(b, 0x14):]); err == nil {
			t = x
		}
	}
	mdl := b[le32(b, 0x10):]
	_, ms := dic(mdl, 8)
	m := mdl[le32(mdl, ms[0]):]
	sbc, mats, shps := int(le32(m, 4)), m[le32(m, 8):], m[le32(m, 12):]
	escala, inversa := fx(le32(m, 0x1C)), fx(le32(m, 0x20))

	// materiais: cores, e a textura e a paleta ligadas a cada um pelo nome
	_, mp := dic(mats, 4)
	materiais := make([]material, len(mp))
	texDe, palDe := make([]string, len(mp)), make([]string, len(mp))
	ligar := func(p int, destino []string) {
		ns, ds := dic(mats, p)
		for k, n := range ns {
			l := int(le16(mats, ds[k]))
			for q := 0; q < int(mats[ds[k]+2]); q++ {
				if i := int(mats[l+q]); i < len(destino) {
					destino[i] = n
				}
			}
		}
	}
	ligar(int(le16(mats, 0)), texDe)
	ligar(int(le16(mats, 2)), palDe)
	for i, p := range mp {
		x := mats[le32(mats, p):]
		dif, par, atr := le32(x, 4), le32(x, 20), le32(x, 12)
		k := material{cor: rgb15(dif), alfa: float64(atr>>16&31) / 31, escS: 1, escT: 1, luzes: atr & 15, face: atr >> 6 & 3}
		amb, emi := rgb15(dif>>16), rgb15(le32(x, 8)>>16)
		for c := range k.cor { // luz do dia, sem direção
			k.cor[c] = math.Min(1, k.cor[c]*.75+amb[c]*.45+emi[c])
		}
		if k.alfa == 0 {
			k.alfa = 1
		}
		rep := func(rp, es uint32) int { return int(par>>rp&1) * (1 + int(par>>es&1)) }
		k.repS, k.repT = rep(16, 18), rep(17, 19)
		if texDe[i] != "" && t != nil {
			k.img = t.imagem(texDe[i], palDe[i])
		}
		// escala e deslocamento da textura, quando existem
		if flag := le16(x, 30); flag&1 != 0 && len(x) >= 64 {
			q := 44
			if flag&2 == 0 {
				k.escS, k.escT = fx(le32(x, q)), fx(le32(x, q+4))
				q += 8
			}
			if flag&4 == 0 {
				q += 4
			}
			if flag&8 == 0 {
				k.desS, k.desT = fx(le32(x, q)), fx(le32(x, q+4))
			}
		}
		materiais[i] = k
	}

	// posição de cada parte
	_, np := dic(m, 0x40)
	nos := make([]matriz, len(np))
	for i, p := range np {
		nos[i] = lerNo(m[0x40+int(le32(m, p)):])
	}
	_, sp := dic(shps, 0)

	var saida []triangulo
	pilha := make([]matriz, 32)
	for i := range pilha {
		pilha[i] = identidade
	}
	atual, mat, visivel := identidade, material{cor: [3]float64{1, 1, 1}, alfa: 1, escS: 1, escT: 1}, true
	for p := sbc; p < len(m); {
		op := m[p]
		p++
		switch op & 31 {
		case 0:
		case 1:
			return saida, nil
		case 2:
			visivel = m[p+1]&1 != 0
			p += 2
		case 3:
			atual = pilha[m[p]&31]
			p++
		case 4:
			if int(m[p]) < len(materiais) {
				mat = materiais[m[p]]
			}
			p++
		case 5:
			if int(m[p]) < len(sp) && visivel {
				x := shps[le32(shps, sp[m[p]]):]
				d := x[le32(x, 8):]
				saida = desenharLista(saida, d[:le32(x, 12)], atual, pilha, mat)
			}
			p++
		case 6: // junta a parte à posição da de cima
			no := int(m[p])
			p += 3
			guardar, usar := -1, -1
			if op&0x20 != 0 {
				guardar = int(m[p] & 31)
				p++
			}
			if op&0x40 != 0 {
				usar = int(m[p] & 31)
				p++
			}
			if usar >= 0 {
				atual = pilha[usar]
			}
			if no < len(nos) {
				atual = atual.vezes(nos[no])
			}
			if guardar >= 0 {
				pilha[guardar] = atual
			}
		case 7, 8:
			p++
			if op&0x20 != 0 {
				p++
			}
			if op&0x40 != 0 {
				p++
			}
		case 9:
			p += 2 + int(m[p+1])*3
		case 10:
			p += 8
		case 11:
			e := escala
			if op&0x20 != 0 {
				e = inversa
			}
			atual = atual.vezes(matriz{e, 0, 0, 0, 0, e, 0, 0, 0, 0, e, 0})
		case 12, 13:
			p += 2
		default:
			return saida, errors.New("modelo com comando desconhecido")
		}
	}
	return saida, nil
}

// lerNo monta a posição, o giro e o tamanho de uma parte do modelo.
func lerNo(b []byte) matriz {
	f, m00 := le16(b, 0), fx16(le16(b, 2))
	p := 4
	var t, e [3]float64
	e = [3]float64{1, 1, 1}
	if f&1 == 0 {
		t = [3]float64{fx(le32(b, p)), fx(le32(b, p+4)), fx(le32(b, p+8))}
		p += 12
	}
	g := [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1} // por colunas, como no arquivo
	if f&8 != 0 {                              // giro de um eixo só, resumido
		a, c := fx16(le16(b, p)), fx16(le16(b, p+2))
		p += 4
		um := 1.0
		if f&0x100 != 0 {
			um = -1
		}
		c2, d := c, a
		if f&0x200 != 0 {
			c2 = -c
		}
		if f&0x400 != 0 {
			d = -a
		}
		k := int(f >> 4 & 15)
		g = [9]float64{}
		g[k%9] = um
		var ls, cs []int
		for i := 0; i < 3; i++ {
			if i != k/3 {
				ls = append(ls, i)
			}
			if i != k%3 {
				cs = append(cs, i)
			}
		}
		g[ls[0]*3+cs[0]], g[ls[0]*3+cs[1]], g[ls[1]*3+cs[0]], g[ls[1]*3+cs[1]] = a, c, c2, d
	} else if f&2 == 0 {
		g[0] = m00
		for i := 1; i < 9; i++ {
			g[i] = fx16(le16(b, p))
			p += 2
		}
	}
	if f&4 == 0 {
		e = [3]float64{fx(le32(b, p)), fx(le32(b, p+4)), fx(le32(b, p+8))}
	}
	return matriz{g[0] * e[0], g[3] * e[1], g[6] * e[2], t[0], g[1] * e[0], g[4] * e[1], g[7] * e[2], t[1], g[2] * e[0], g[5] * e[1], g[8] * e[2], t[2]}
}

// desenharLista segue os comandos de vídeo do DS e junta os triângulos.
func desenharLista(saida []triangulo, d []byte, atual matriz, pilha []matriz, mat material) []triangulo {
	tamanhos := map[byte]int{0x10: 1, 0x11: 0, 0x12: 1, 0x13: 1, 0x14: 1, 0x15: 0, 0x16: 16, 0x17: 12, 0x18: 16, 0x19: 12, 0x1A: 9, 0x1B: 3, 0x1C: 3,
		0x20: 1, 0x21: 1, 0x22: 1, 0x23: 2, 0x24: 1, 0x25: 1, 0x26: 1, 0x27: 1, 0x28: 1, 0x29: 1, 0x2A: 1, 0x2B: 1, 0x30: 1, 0x31: 1, 0x32: 1, 0x33: 1, 0x34: 32, 0x40: 1, 0x41: 0}
	var vs []vertice
	tipo := uint32(0)
	x, y, z, s, t := 0.0, 0.0, 0.0, 0.0, 0.0
	cor := mat.cor
	tri := func(a, b, c vertice) {
		saida = append(saida, triangulo{v: [3]vertice{a, b, c}, img: mat.img, repS: mat.repS, repT: mat.repT})
	}
	novo := func() {
		v := vertice{s: s*mat.escS + mat.desS, t: t*mat.escT + mat.desT, r: cor[0], g: cor[1], b: cor[2], a: mat.alfa}
		v.x, v.y, v.z = atual.em(x, y, z)
		vs = append(vs, v)
		n := len(vs)
		switch tipo {
		case 0:
			if n%3 == 0 {
				tri(vs[n-3], vs[n-2], vs[n-1])
			}
		case 1:
			if n%4 == 0 {
				tri(vs[n-4], vs[n-3], vs[n-2])
				tri(vs[n-4], vs[n-2], vs[n-1])
			}
		case 2:
			if n >= 3 {
				tri(vs[n-3], vs[n-2], vs[n-1])
			}
		case 3:
			if n >= 4 && n%2 == 0 {
				tri(vs[n-4], vs[n-3], vs[n-2])
				tri(vs[n-3], vs[n-1], vs[n-2])
			}
		}
	}
	dez := func(v uint32) float64 { return float64(int32(v<<22)>>22) / 4096 }
	for p := 0; p+4 <= len(d); {
		ops := d[p : p+4]
		p += 4
		for _, op := range ops {
			n := tamanhos[op]
			if p+n*4 > len(d) {
				return saida
			}
			a := d[p : p+n*4]
			p += n * 4
			switch op {
			case 0x14:
				atual = pilha[a[0]&31]
			case 0x1B:
				atual = atual.vezes(matriz{fx(le32(a, 0)), 0, 0, 0, 0, fx(le32(a, 4)), 0, 0, 0, 0, fx(le32(a, 8)), 0})
			case 0x20:
				cor = rgb15(le32(a, 0))
			case 0x21:
				cor = mat.cor
			case 0x22:
				s, t = float64(int16(le16(a, 0)))/16, float64(int16(le16(a, 2)))/16
			case 0x23:
				x, y, z = fx16(le16(a, 0)), fx16(le16(a, 2)), fx16(le16(a, 4))
				novo()
			case 0x24:
				v := le32(a, 0)
				x, y, z = dez(v)*64, dez(v>>10)*64, dez(v>>20)*64
				novo()
			case 0x25:
				x, y = fx16(le16(a, 0)), fx16(le16(a, 2))
				novo()
			case 0x26:
				x, z = fx16(le16(a, 0)), fx16(le16(a, 2))
				novo()
			case 0x27:
				y, z = fx16(le16(a, 0)), fx16(le16(a, 2))
				novo()
			case 0x28:
				v := le32(a, 0)
				x, y, z = x+dez(v), y+dez(v>>10), z+dez(v>>20)
				novo()
			case 0x40:
				tipo, vs = le32(a, 0)&3, nil
			}
		}
	}
	return saida
}

// tela guarda o desenho do mundo inteiro, visto de cima.
type tela struct {
	l, a  int
	cor   []uint32
	fundo []float32 // altura do que já foi desenhado
}

func novaTela(l, a int) *tela {
	t := &tela{l: l, a: a, cor: make([]uint32, l*a), fundo: make([]float32, l*a)}
	for i := range t.fundo {
		t.fundo[i] = -1e9
	}
	return t
}

func dobra(v float64, n, rep int) int {
	i := int(math.Floor(v))
	switch rep {
	case 0:
		return max(0, min(n-1, i))
	case 1:
		return ((i % n) + n) % n
	}
	i = ((i % (2 * n)) + 2*n) % (2 * n)
	if i >= n {
		i = 2*n - 1 - i
	}
	return i
}

// inclinacao é quanto um ponto sobe na tela para cada passo de altura: mostra a frente das casas.
const inclinacao = .7

// pintar desenha os triângulos; (px, pz) é o canto da tela no mundo, em passos, e e, quantos pontos
// cada passo ocupa. Os transparentes vêm depois dos opacos.
func (t *tela) pintar(ts []triangulo, px, pz, e float64) {
	for passo := 0; passo < 2; passo++ {
		for i := range ts {
			k := &ts[i]
			meio := k.v[0].a < 1 || k.img != nil && k.img.vazia
			if meio != (passo == 1) {
				continue
			}
			t.triangulo(k, px, pz, e)
		}
	}
}

func (t *tela) triangulo(k *triangulo, px, pz, e float64) {
	var x, y [3]float64
	for i, v := range k.v {
		x[i], y[i] = (v.x-px)*e, (v.z-pz-v.y*inclinacao)*e
	}
	area := (x[1]-x[0])*(y[2]-y[0]) - (x[2]-x[0])*(y[1]-y[0])
	if math.Abs(area) < 1e-6 {
		return
	}
	x0, x1 := int(math.Max(0, math.Floor(min(x[0], x[1], x[2])))), int(math.Min(float64(t.l-1), math.Ceil(max(x[0], x[1], x[2]))))
	y0, y1 := int(math.Max(0, math.Floor(min(y[0], y[1], y[2])))), int(math.Min(float64(t.a-1), math.Ceil(max(y[0], y[1], y[2]))))
	// quanto cada vértice pesa muda sempre o mesmo de um ponto para o seguinte
	d1x, d1y := (y[2]-y[0])/area, -(x[2]-x[0])/area
	d2x, d2y := -(y[1]-y[0])/area, (x[1]-x[0])/area
	v := &k.v
	for j := y0; j <= y1; j++ {
		cx, cy := float64(x0)+.5-x[0], float64(j)+.5-y[0]
		b1, b2 := cx*d1x+cy*d1y-d1x, cx*d2x+cy*d2y-d2x
		dentro := false
		for i := x0; i <= x1; i++ {
			b1, b2 = b1+d1x, b2+d2x
			b0 := 1 - b1 - b2
			if b0 < 0 || b1 < 0 || b2 < 0 {
				if dentro {
					break
				}
				continue
			}
			dentro = true
			alt := float32(b0*v[0].y + b1*v[1].y + b2*v[2].y)
			q := j*t.l + i
			if alt < t.fundo[q] {
				continue
			}
			c := uint32(0xFFFFFFFF)
			if k.img != nil {
				s, u := b0*v[0].s+b1*v[1].s+b2*v[2].s, b0*v[0].t+b1*v[1].t+b2*v[2].t
				c = k.img.cor[dobra(u, k.img.a, k.repT)*k.img.l+dobra(s, k.img.l, k.repS)]
			}
			a := float64(c>>24) / 255 * v[0].a
			if a < .02 {
				continue
			}
			var r uint32 = 0xFF000000
			antes := t.cor[q]
			for n, m := range [3]float64{b0*v[0].b + b1*v[1].b + b2*v[2].b, b0*v[0].g + b1*v[1].g + b2*v[2].g, b0*v[0].r + b1*v[1].r + b2*v[2].r} {
				f := float64(c>>(8*n)&255)*m*a + float64(antes>>(8*n)&255)*(1-a)
				r |= uint32(math.Min(255, f)) << (8 * n)
			}
			t.cor[q] = r
			if a > .5 {
				t.fundo[q] = alt
			}
		}
	}
}
