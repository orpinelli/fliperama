package main

import (
	"fmt"
	"math"
	"sort"
)

// Onde cada Pokémon pode ser pego, tirado da ROM: o mato, a água, as pedras e as árvores de cada mapa,
// a Zona de Safári e o concurso de insetos. Os que só existem em um lugar (lendários, presentes e
// prêmios) estão nos roteiros do jogo, e aqui em uma lista.

var (
	dias  = []string{"manhã", "dia", "noite"}
	varas = []string{"velha", "boa", "super"}
)

// vida é o que aparece em um mapa (ou em vários), por lugar do chão.
type vida struct {
	mato, agua, pesca, pedras []bicho
	arvores                   [3][]bicho // comuns, raras e secretas
	hoenn, sinnoh, enxame     []bicho    // com o rádio ligado, e quando ele avisa
	vistos                    map[int]bool
}

func (v *vida) todasArvores() (l []bicho) {
	for _, a := range v.arvores {
		for _, b := range a {
			achou := false
			for k := range l {
				if l[k].especie == b.especie {
					l[k].chance, achou = max(l[k].chance, b.chance), true
				}
			}
			if !achou {
				l = append(l, b)
			}
		}
	}
	return
}

// enxames diz em que mapas o rádio pode avisar de um: 0 no mato, 1 surfando, 2 pescando.
var enxames = map[int]int{9: 0, 11: 0, 17: 0, 20: 2, 21: 0, 91: 1, 36: 2, 29: 0, 31: 1, 38: 0, 39: 0, 42: 0, 46: 2, 47: 0, 151: 0, 119: 0, 176: 0, 147: 0, 54: 1, 73: 2}

func (g *guia) somarVida(v *vida, m int) {
	if v.vistos == nil {
		v.vistos = map[int]bool{}
	}
	if t, err := narc(g.arvores, m); err == nil && len(t) >= 76 {
		for grupo := 0; grupo < 3; grupo++ {
			if grupo < 2 && le16(t, 0) == 0 || grupo == 2 && le16(t, 2) == 0 {
				continue
			}
			var e []int
			for k := 0; k < 6; k++ {
				e = append(e, int(le16(t, 4+grupo*24+k*4)))
			}
			v.arvores[grupo] = somar(v.arvores[grupo], e, []int{50, 15, 15, 10, 5, 5}, 0)
		}
	}
	const concurso, safari = 487, 357 // o que há neles não está nesta tabela
	banco := int(g.prog[tabelaMapas-inicioProg+m*24])
	if banco == 255 || v.vistos[banco] || m == concurso || m == safari {
		return
	}
	v.vistos[banco] = true
	b, err := narc(g.encontros, banco)
	if err != nil || len(b) != 196 {
		return
	}
	ler := func(ini, n, passo int) (e []int) {
		for k := 0; k < n; k++ {
			e = append(e, int(le16(b, ini+k*passo)))
		}
		return
	}
	if b[0] > 0 {
		for q := 0; q < 3; q++ {
			v.mato = somar(v.mato, ler(0x14+q*24, 12, 2), []int{20, 20, 10, 10, 10, 10, 5, 5, 4, 4, 1, 1}, q)
		}
		v.hoenn = somar(v.hoenn, ler(0x5C, 2, 2), []int{20, 20}, 0)
		v.sinnoh = somar(v.sinnoh, ler(0x60, 2, 2), []int{20, 20}, 0)
	}
	if b[1] > 0 {
		v.agua = somar(v.agua, ler(0x66, 5, 4), []int{60, 30, 5, 4, 1}, 0)
	}
	if b[2] > 0 {
		v.pedras = somar(v.pedras, ler(0x7A, 2, 4), []int{90, 10}, 0)
	}
	for q := 0; q < 3; q++ {
		if b[3+q] > 0 {
			v.pesca = somar(v.pesca, ler(0x82+q*20, 5, 4), []int{60, 30, 5, 4, 1}, q)
		}
		if b[3+q] > 0 && q > 0 { // à noite, um dos peixes dá lugar a outro
			v.pesca = somar(v.pesca, ler(0xC0, 1, 2), []int{[]int{0, 4, 30}[q]}, q)
		}
	}
	if k, ok := enxames[m]; ok {
		v.enxame = somar(v.enxame, ler([]int{0xBC, 0xBE, 0xC2}[k], 1, 2), []int{[]int{40, 60, 100}[k]}, 0)
	}
}

// O que há em cada passo do chão. Das árvores em que se dá cabeçada, só algumas têm Pokémon, e quais
// depende do número do treinador: o núcleo resolve com a tabela de tiposDeArvore.
const (
	chaoNada = iota
	chaoMato
	chaoAgua
	chaoArvore      // sem nada
	chaoFormas = 16 // em diante, a linha da tabela
)

// os tipos de detalhe, e os bits de onde um Pokémon está
const (
	noMato = iota + 1
	naAgua
	naComum
	naRara
	naSecreta
	emNenhuma
)

// tiposDeArvore repete as tabelas do jogo: para mapas com 1, 2, 3, 4 e 5 ou mais árvores, o que a
// árvore de cada lugar é (0 comum, 1 rara, - nada) conforme o último algarismo do número do treinador.
// A última linha é a das secretas.
var tiposDeArvore = func() (t [][10]byte) {
	for _, grupo := range [][10]string{
		{"0", "1", "0", "1", "0", "1", "0", "1", "0", "1"},
		{"01", "10", "01", "10", "01", "10", "01", "10", "01", "10"},
		{"01-", "0-1", "10-", "1-0", "-01", "-10", "01-", "0-1", "10-", "1-0"},
		{"-001", "1-00", "11-0", "011-", "0011", "-010", "1-01", "01-0", "101-", "0101"},
		{"-0011", "1-001", "11-00", "011-0", "0011-", "-0101", "1-010", "01-01", "101-0", "0101-"}} {
		for coluna := range grupo[0] {
			var l [10]byte
			for d, s := range grupo {
				l[d] = map[byte]byte{'0': naComum, '1': naRara, '-': emNenhuma}[s[coluna]]
			}
			t = append(t, l)
		}
	}
	var secreta [10]byte
	for d := range secreta {
		secreta[d] = naSecreta
	}
	return append(t, secreta)
}()

// formaDaArvore é a linha da tabela para a árvore i de um mapa com n.
func formaDaArvore(i, n int) int {
	if n >= 5 {
		return 10 + i%5
	}
	return n*(n-1)/2 + i
}

// chao diz o que há em cada passo da cena, no lugar em que ele aparece no desenho: o que é alto sobe.
func (m *mundo) chao(g *guia) ([]byte, error) {
	const comportamentos = 0x020FCA74 // o que cada tipo de chão faz: bit 0 água, bit 1 tem Pokémon
	arvores := map[[2]int]byte{}
	lidos := map[int]bool{}
	for _, x := range m.mapas {
		mapa := int(x)
		if mapa >= nMapas || lidos[mapa] {
			continue
		}
		lidos[mapa] = true
		t, err := narc(g.arvores, mapa)
		if err != nil || len(t) < 76 {
			continue
		}
		n, s := int(le16(t, 0)), int(le16(t, 2))
		for k := 0; k < (n+s)*6 && 80+k*4 <= len(t); k++ {
			forma := len(tiposDeArvore) - 1
			if k < n*6 {
				forma = formaDaArvore(k/6, n)
			}
			arvores[[2]int{int(int16(le16(t, 76+k*4))), int(int16(le16(t, 78+k*4)))}] = byte(chaoFormas + forma)
		}
	}
	saida := make([]byte, m.l*m.a*1024)
	larg := m.l * 32
	por := func(x, z int, c byte) {
		if z >= 0 && z < m.a*32 {
			saida[z*larg+x] = c
		}
	}
	for z := 0; z < m.a*32; z++ {
		for bx := 0; bx < m.l; bx++ {
			i := z/32*m.l + bx
			if m.blocos[i] == semBloco || int(m.mapas[i]) >= nMapas {
				continue
			}
			b, err := narc(m.terreno, int(m.blocos[i]))
			if err != nil {
				return nil, err
			}
			tipos := b[20+int(le16(b, 18)):]
			for x := 0; x < 32; x++ {
				tipo := tipos[(z%32*32+x)*2]
				faz, c := g.prog[comportamentos-inicioProg+int(tipo)], byte(chaoNada)
				switch {
				case tipo == 6:
					c = chaoArvore
					if a, ok := arvores[[2]int{bx*32 + x, z}]; ok {
						c = a
					}
				case faz&1 != 0:
					c = chaoAgua
				case faz&3 == 2:
					c = chaoMato
				default:
					continue
				}
				v := z - int(math.Round((relevo(b, x, z%32)+float64(m.alturas[i])/2)*inclinacao))
				por(bx*32+x, v, c)
				if c >= chaoArvore { // a copa fica por cima do que está atrás
					por(bx*32+x, v-1, c)
					por(bx*32+x, v-2, c)
				}
			}
		}
	}
	return saida, nil
}

// relevo é a altura do chão em um passo do bloco, em passos. Ela vem em placas: dois cantos, uma
// inclinação e uma altura.
func relevo(b []byte, x, z int) float64 {
	p := 20 + int(le16(b, 18)) + int(le32(b, 0)) + int(le32(b, 4)) + int(le32(b, 8))
	if p+16 > len(b) || string(b[p:p+4]) != "BDHC" {
		return 0
	}
	pontos, normais := p+16, p+16+int(le16(b, p+4))*8
	alturas := normais + int(le16(b, p+6))*12
	placas := alturas + int(le16(b, p+8))*4
	px, pz := float64(x-16)*16+8, float64(z-16)*16+8
	alta, tem := 0.0, false
	for k := 0; k < int(le16(b, p+10)); k++ {
		q := placas + k*8
		c, d := pontos+int(le16(b, q))*8, pontos+int(le16(b, q+2))*8
		x0, z0, x1, z1 := fx(le32(b, c)), fx(le32(b, c+4)), fx(le32(b, d)), fx(le32(b, d+4))
		if px < min(x0, x1) || px > max(x0, x1) || pz < min(z0, z1) || pz > max(z0, z1) {
			continue
		}
		n := normais + int(le16(b, q+4))*12
		nx, ny, nz := fx(le32(b, n)), fx(le32(b, n+4)), fx(le32(b, n+8))
		if ny == 0 {
			continue
		}
		if h := -(nx*px + nz*pz + fx(le32(b, alturas+int(le16(b, q+6))*4))) / ny / 16; !tem || h > alta {
			alta, tem = h, true
		}
	}
	return alta
}

// detalhe monta as páginas do que foi clicado no mapa: o mato, a água ou uma árvore.
func (g *guia) detalhe(mapa, tipo int) []*pagina {
	g.paginas, g.figura = nil, 0
	grupo := int(g.prog[tabelaMapas-inicioProg+mapa*24+18])
	if grupo >= len(g.nomes) {
		return nil
	}
	var v vida
	g.somarVida(&v, mapa)
	g.titulo = g.nomes[grupo]
	vazia := false
	switch tipo {
	case noMato:
		vazia = len(v.mato) == 0
	case naAgua:
		vazia = len(v.agua)+len(v.pesca) == 0
	case naComum, naRara, naSecreta:
		vazia = len(v.arvores[tipo-naComum]) == 0
	}
	if vazia {
		return nil
	}
	g.folha()
	switch tipo {
	case noMato:
		g.bichos("No mato", v.mato, dias...)
		if k, ok := enxames[mapa]; ok && k == 0 {
			g.bichos("Se o rádio avisar", v.enxame)
		}
		g.bichos("Som de Hoenn (qua.)", v.hoenn)
		g.bichos("Som de Sinnoh (qui.)", v.sinnoh)
	case naAgua:
		g.bichos("Surfando", v.agua)
		g.bichos("Pescando", v.pesca, varas...)
		if k, ok := enxames[mapa]; ok && k > 0 {
			g.bichos("Se o rádio avisar", v.enxame)
		}
	case emNenhuma:
		g.texto("Desta árvore não cai nenhum Pokémon.")
		if len(v.todasArvores()) > 0 {
			g.texto("Use a Cabeçada nas que estão brilhando no mapa.")
		}
	default:
		g.bichos([]string{"Árvore comum", "Árvore rara", "Árvore secreta"}[tipo-naComum], v.arvores[tipo-naComum])
		g.texto("Use a Cabeçada nela. Nem sempre cai um Pokémon.")
	}
	return g.numerar()
}

// onde é um jeito de pegar um Pokémon.
type onde struct {
	mapa, tipo int // tipo 0: um ponto só, sem chão para mostrar
	como       string
	chance     int
	quando     [3]bool
	nomes      []string
}

// unicos são os Pokémon que não aparecem ao acaso.
var unicos = []struct {
	especie, mapa int
	como          string
}{
	{144, 456, "No fundo das ilhas, nível 50"}, {145, 18, "Em frente à usina, nível 50"}, {146, 462, "Dentro da caverna, nível 50"},
	{150, 451, "No fundo da caverna, nível 70"}, {243, -1, "Anda solto por Johto: está no mapa"}, {244, -1, "Anda solto por Johto: está no mapa"},
	{245, 29, "No fim da rota, nível 40, depois de encontrá-lo em Johto e em Vermilion"}, {249, 244, "No fundo das ilhas, com a Asa Prateada"}, {250, 340, "No alto da torre, com a Asa Arco-Íris"},
	{380, -1, "Anda solta por Kanto: está no mapa"}, {382, 525, "Com o Orbe Azul, nível 50"}, {384, 526, "Com o Orbe Jade, nível 50"},
	{185, 40, "A árvore estranha, nível 20"}, {143, 19, "Dormindo na rota, nível 50"}, {130, 88, "O vermelho, no meio do lago, nível 30"}, {131, 154, "Às sextas, no fundo, nível 20"},
	{101, 248, "No gerador, nível 23"}, {236, 252, "Presente do Kiyo"}, {147, 288, "Presente do Mestre Dragão"}, {133, 203, "Presente do Bill"}, {175, 157, "Ovo de presente"},
	{72, -2, ""}, {21, 101, "Emprestado pelo guarda"}, {213, 232, "Emprestado pelo Kirk"},
	{152, 61, "Um dos três, no começo"}, {155, 61, "Um dos três, no começo"}, {158, 61, "Um dos três, no começo"},
	{1, 505, "Um dos três, depois de vencer o Red"}, {4, 505, "Um dos três, depois de vencer o Red"}, {7, 505, "Um dos três, depois de vencer o Red"},
	{252, 402, "Um dos três, do Steven, depois do Red"}, {255, 402, "Um dos três, do Steven, depois do Red"}, {258, 402, "Um dos três, do Steven, depois do Red"},
	{63, 536, "Prêmio do Salão de jogos"}, {23, 536, "Prêmio do Salão de jogos"}, {147, 536, "Prêmio do Salão de jogos"},
	{122, 382, "Prêmio do Salão de jogos"}, {133, 382, "Prêmio do Salão de jogos"}, {137, 382, "Prêmio do Salão de jogos"},
	{142, 471, "Fóssil: Âmbar Antigo"}, {138, 471, "Fóssil Hélice"}, {140, 471, "Fóssil Domo"}, {345, 471, "Fóssil Raiz"}, {347, 471, "Fóssil Garra"}, {410, 471, "Fóssil Armadura"}, {408, 471, "Fóssil Crânio"},
}

const mapaSafari, mapaParque = 174, 96

// capturas lista, por espécie, todos os jeitos de pegar cada uma.
func (g *guia) capturas(r *romDS) (map[int][]onde, error) {
	l := map[int][]onde{}
	for _, u := range unicos {
		if u.mapa != -2 {
			l[u.especie] = append(l[u.especie], onde{mapa: u.mapa, como: u.como, chance: 100})
		}
	}
	for m := 1; m < nMapas; m++ {
		if grupo := int(g.prog[tabelaMapas-inicioProg+m*24+18]); grupo < 126 || grupo >= len(g.nomes) { // só Johto e Kanto
			continue
		}
		var v vida
		g.somarVida(&v, m)
		por := func(bs []bicho, tipo int, como string, nomes []string) {
			for _, b := range bs {
				l[b.especie] = append(l[b.especie], onde{m, tipo, como, b.chance, b.quando, nomes})
			}
		}
		por(v.mato, noMato, "Andando", dias)
		por(v.agua, naAgua, "Surfando", nil)
		por(v.pesca, naAgua, "Pescando", varas)
		por(v.pedras, 0, "Quebrando pedras", nil)
		por(v.arvores[0], naComum, "Cabeçada, comum", nil)
		por(v.arvores[1], naRara, "Cabeçada, rara", nil)
		por(v.arvores[2], naSecreta, "Cabeçada, secreta", nil)
		por(v.enxame, noMato, "Se o rádio avisar", nil)
		por(v.hoenn, noMato, "Som de Hoenn (qua.)", nil)
		por(v.sinnoh, noMato, "Som de Sinnoh (qui.)", nil)
	}
	// Zona de Safári: cada área tem listas para o mato, a água e as três varas, e outras que dependem
	// dos objetos colocados nela
	areas, err := g.l.lista(429)
	if err != nil {
		return nil, err
	}
	safari, err := r.achar("a", "2", "3", "0")
	if err != nil {
		return nil, err
	}
	for a := 0; a < 12; a++ {
		b, err := narc(safari, a)
		if err != nil {
			return nil, err
		}
		p := 8
		for lista := 0; lista < 5; lista++ {
			extras := int(b[lista])
			for k := 0; k < 30+extras*3; k++ {
				e, como, q := int(le16(b, p+k*4)), []string{"andando", "surfando", "vara velha", "vara boa", "super vara"}[lista], k/10
				if k >= 30 {
					como, q = como+", com objetos", (k-30)/max(1, extras)
				}
				achou := false
				for i := range l[e] {
					if o := &l[e][i]; o.mapa == mapaSafari && o.como == como && o.tipo == -1-a {
						o.quando[q], achou = true, true
					}
				}
				if e > 0 && !achou {
					o := onde{mapa: mapaSafari, tipo: -1 - a, como: como, nomes: dias}
					o.quando[q] = true
					l[e] = append(l[e], o)
				}
			}
			p += (30+extras*3)*4 + extras*4
		}
	}
	g.areas = areas[16:28]
	insetos, err := r.achar("data", "mushi", "mushi_encount.bin")
	if err != nil {
		return nil, err
	}
	for k := 0; k+8 <= len(insetos); k += 8 {
		e, como := int(le16(insetos, k)), "Concurso de insetos"
		if k >= 160 {
			como += ", depois da Liga"
		}
		tem := false
		for _, o := range l[e] {
			tem = tem || o.mapa == mapaParque && len(o.como) >= 19 && o.como[:19] == "Concurso de insetos"
		}
		if !tem {
			l[e] = append(l[e], onde{mapa: mapaParque, como: como})
		}
	}
	delete(l, 0)
	return l, nil
}

// pontoNoMundo é onde mostrar um mapa: o dos lugares fechados é a entrada deles.
type pontoNoMundo struct{ mapa, x, z, chao int }

// paginasDe monta as páginas de um Pokémon e diz os pontos do mapa onde ele está.
func (g *guia) paginasDe(especie int, l []onde, ponto func(mapa, tipo int) (x, z int, ok bool)) ([]*pagina, []pontoNoMundo) {
	g.paginas, g.titulo, g.figura = nil, g.pokemon[especie], especie
	defer func() { g.figura = 0 }()
	type grupo struct {
		nome   int
		chance int
		itens  []onde
	}
	var grupos []*grupo
	for _, o := range l {
		nome := 0
		if o.mapa >= 0 {
			nome = int(g.prog[tabelaMapas-inicioProg+o.mapa*24+18])
		}
		var q *grupo
		for _, x := range grupos {
			if x.nome == nome {
				q = x
			}
		}
		if q == nil {
			q = &grupo{nome: nome}
			grupos = append(grupos, q)
		}
		q.chance = max(q.chance, o.chance)
		achou := false
		for i := range q.itens { // andares diferentes do mesmo lugar
			if x := &q.itens[i]; x.como == o.como && (o.tipo >= 0 || x.tipo == o.tipo) {
				achou = true
				x.chance = max(x.chance, o.chance)
				for k := range x.quando {
					x.quando[k] = x.quando[k] || o.quando[k]
				}
			}
		}
		if !achou {
			q.itens = append(q.itens, o)
		}
	}
	sort.SliceStable(grupos, func(i, j int) bool { return grupos[i].chance > grupos[j].chance })

	var pontos []pontoNoMundo
	vistos := map[[2]int]int{}
	lugar := func(o onde) (pontoNoMundo, bool) {
		if o.mapa < 0 {
			return pontoNoMundo{}, false
		}
		x, z, ok := ponto(o.mapa, max(0, o.tipo))
		return pontoNoMundo{o.mapa, x, z, 1 << max(0, o.tipo)}, ok
	}
	for _, o := range l {
		p, ok := lugar(o)
		if !ok {
			continue
		}
		if i, tem := vistos[[2]int{p.mapa, p.x<<16 | p.z}]; tem {
			pontos[i].chao |= p.chao
		} else {
			vistos[[2]int{p.mapa, p.x<<16 | p.z}] = len(pontos)
			pontos = append(pontos, p)
		}
	}

	g.folha()
	for _, q := range grupos {
		alt := 4
		if q.nome > 0 {
			alt += len(g.quebrar(g.nomes[q.nome], larguraGuia-14)) * 14
		}
		linhas := make([][]int, len(q.itens))
		for i, o := range q.itens {
			t := g.l.letras(o.como)
			if o.tipo < 0 {
				t = append(append(append([]int{}, g.areas[-1-o.tipo]...), g.l.letras(": ")...), t...)
			}
			linhas[i] = t
		}
		medir := func(i int) int {
			larg, h := larguraGuia-22, 0
			if q.itens[i].tipo >= 0 && q.itens[i].chance > 0 && q.itens[i].chance < 100 {
				larg -= 28
			}
			h = len(g.quebrar(linhas[i], larg)) * 14
			if q.itens[i].nomes != nil {
				h += 13
			}
			return h
		}
		p := g.espaco(alt+medir(0), nil)
		ini := p.y
		if q.nome > 0 {
			p.y += g.paragrafo(p, 8, p.y, larguraGuia-14, g.nomes[q.nome], corTexto)
		}
		ligar := func(ate int) {
			for _, o := range q.itens {
				if x, ok := lugar(o); ok {
					p.ligas = append(p.ligas, liga{ini, ate, false, uint32(x.x) | uint32(x.z)<<16})
					return
				}
			}
		}
		for i, o := range q.itens {
			if p.y+medir(i) > fimGuia {
				ligar(p.y)
				p = g.folha()
				ini = p.y
			}
			larg := larguraGuia - 22
			if o.tipo >= 0 && o.chance > 0 && o.chance < 100 {
				larg -= 28
				g.escrever(p, larguraGuia-6, p.y, g.l.letras(fmt.Sprintf("%d%%", o.chance)), corVerde, true)
			}
			p.y += g.paragrafo(p, 16, p.y, larg, linhas[i], corSuave)
			if o.nomes != nil {
				g.sinais(p, 16, p.y-1, o.quando, o.nomes)
				p.y += 13
			}
		}
		ligar(p.y)
		p.y += 4
	}
	return g.numerar(), pontos
}
