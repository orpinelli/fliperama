package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// O guia são as páginas que aparecem ao lado do mapa grande: o que há em cada lugar, o que cada loja
// vende e quais Pokémon aparecem ali. Nomes, preços e listas saem da ROM; só as frases sobre as
// cidades são nossas.

const larguraGuia, alturaGuia = 200, 384

// notas diz o que há de importante em cada lugar, pelo número do mapa.
var notas = map[int][]string{
	49:  {"Casa do Red", "Lab. do Prof. Carvalho"},
	50:  {"Centro Pokémon", "Ginásio: Blue (vários tipos)"},
	51:  {"Centro Pokémon", "Ginásio: Brock (Pedra)", "Museu de Ciências"},
	52:  {"Centro Pokémon", "Ginásio: Misty (Água)"},
	53:  {"Centro Pokémon", "Torre de Rádio de Kanto"},
	54:  {"Centro Pokémon", "Ginásio: Lt. Surge (Elétrico)", "Porto: S.S. Aqua", "Fã-clube Pokémon"},
	55:  {"Centro Pokémon", "Ginásio: Erika (Planta)", "Loja de departamentos", "Salão de jogos"},
	56:  {"Centro Pokémon", "Ginásio: Janine (Veneno)", "Pal Park"},
	57:  {"Centro Pokémon"},
	58:  {"Centro Pokémon", "Liga Pokémon"},
	59:  {"Centro Pokémon", "Ginásio: Sabrina (Psíquico)", "Dojo de Luta", "Silph Co.", "Trem para Goldenrod"},
	60:  {"Sua casa", "Laboratório do Prof. Elm"},
	67:  {"Centro Pokémon"},
	73:  {"Centro Pokémon", "Ginásio: Falkner (Voador)", "Torre Sprout"},
	74:  {"Centro Pokémon", "Ginásio: Bugsy (Inseto)", "Kurt: faz Poké Bolas", "  com apricorns"},
	75:  {"Centro Pokémon", "Ginásio: Chuck (Lutador)", "Farmácia"},
	76:  {"Centro Pokémon", "Ginásio: Whitney (Normal)", "Loja de departamentos", "Torre de Rádio", "Vira-Voltorb", "Loja de bicicletas", "Trem para Saffron"},
	77:  {"Centro Pokémon", "Ginásio: Jasmine (Aço)", "Porto: S.S. Aqua", "Farol"},
	78:  {"Centro Pokémon", "Ginásio: Morty (Fantasma)", "Torre do Sino", "Torre Queimada", "Teatro de Dança"},
	87:  {"Centro Pokémon", "Ginásio: Pryce (Gelo)"},
	89:  {"Centro Pokémon", "Ginásio: Clair (Dragão)", "Toca do Dragão"},
	90:  {"Centro Pokémon", "Entrada da Caverna Prata"},
	96:  {"Concurso de insetos:", "  terça, quinta e sábado", "Caminho do Domo Pokéathlon"},
	36:  {"Centro Pokémon"},
	11:  {"Centro Pokémon"},
	18:  {"Centro Pokémon"},
	174: {"Zona de Safári: os Pokémon", "  mudam conforme a área"},
	146: {"Ginásio: Blaine (Fogo)"},
}

// vizinhos são lugares que não têm um ponto só deles no mapa do Pokégear: grupo de nomes -> grupos.
var vizinhos = map[int][]int{137: {219}, 136: {222}, 195: {234, 228}, 131: {215}, 147: {15}, 112: {229}}

// lojas liga o programa de cada mapa às listas dele em Kanto e Johto; -1 é a loja comum.
var lojas = map[int][]int{6: {27}, 77: {-1, 12}, 88: {28, 29}, 94: {8}, 116: {6, 14}, 742: {-1, 26}, 751: {-1, 25}, 759: {-1, 17}, 768: {-1, 16},
	777: {-1, 14}, 790: {18, 19}, 791: {20}, 792: {21}, 793: {22, 23}, 808: {-1, 24}, 819: {13}, 828: {-1, 15}, 851: {-1, 0}, 858: {-1, 1},
	867: {-1, 2}, 881: {11}, 900: {3, 4}, 901: {5}, 902: {6}, 903: {7}, 912: {-1, 10}, 921: {-1, 9}, 942: {-1, 12}}

// nomeLoja dá nome às que não são a loja comum da cidade.
var nomeLoja = map[int]string{6: "Vendedor", 88: "Lembranças", 94: "Loja do Túnel", 881: "Farmácia", 790: "2º andar", 791: "3º andar", 792: "4º andar", 793: "5º andar",
	900: "2º andar", 901: "3º andar", 902: "4º andar", 903: "5º andar"}

const (
	corFundo = iota + 240
	corFaixa
	corTexto
	corSuave
	corOuro
	corVerde
	corManha
	corDia
	corNoite
	corLinha
)

var coresGuia = map[int]uint32{corFundo: 0xFF17131F, corFaixa: 0xFF241D2D, corTexto: 0xFFF6F0E4, corSuave: 0xFFA79FB8, corOuro: 0xFFFFC857, corVerde: 0xFF7DDC9A,
	corManha: 0xFFFFB27A, corDia: 0xFFFFE27A, corNoite: 0xFF8FA8FF, corLinha: 0xFF3A3047}

type pagina struct {
	pontos []byte
	y      int
}

type guia struct {
	l         *letreiro
	icones    []byte
	itens     [][]int
	pokemon   [][]int
	nomes     [][]int
	prog      []byte
	encontros []byte
	arvores   []byte
	precos    []byte
	paginas   []*pagina
	titulo    []int
}

func (g *guia) pontear(p *pagina, x, y, larg int, des []byte, cor byte) {
	for i, v := range des {
		if a := x + i%larg; v != 0 && a >= 0 && a < larguraGuia && y+i/larg < alturaGuia {
			p.pontos[(y+i/larg)*larguraGuia+a] = cor
		}
	}
}

func (g *guia) escrever(p *pagina, x, y int, t []int, cor byte, direita bool) {
	larg := g.l.largura(t)
	if larg == 0 {
		return
	}
	if direita {
		x -= larg
	}
	g.pontear(p, x, y, larg, g.l.desenhar(t), cor)
}

func (g *guia) retangulo(p *pagina, x, y, l, a int, cor byte) {
	for i := 0; i < l*a; i++ {
		if y+i/l < alturaGuia {
			p.pontos[(y+i/l)*larguraGuia+x+i%l] = cor
		}
	}
}

// folha começa uma página com o nome do lugar no topo.
func (g *guia) folha() *pagina {
	p := &pagina{pontos: make([]byte, larguraGuia*alturaGuia), y: 30}
	for i := range p.pontos {
		p.pontos[i] = corFundo
	}
	g.escrever(p, 10, 6, g.titulo, corOuro, false)
	g.paginas = append(g.paginas, p)
	return p
}

// lugar para mais alt pontos; se não couber, abre outra página e repete o cabeçalho da seção.
func (g *guia) espaco(alt int, cabecalho func(*pagina)) *pagina {
	p := g.paginas[len(g.paginas)-1]
	if p.y+alt > alturaGuia-8 {
		p = g.folha()
		if cabecalho != nil {
			cabecalho(p)
		}
	}
	return p
}

func (g *guia) secao(nome string, depois func(p *pagina, y int)) func(*pagina) {
	return func(p *pagina) {
		g.retangulo(p, 0, p.y, larguraGuia, 18, corFaixa)
		g.escrever(p, 10, p.y+1, g.l.letras(nome), corTexto, false)
		if depois != nil {
			depois(p, p.y+1)
		}
		p.y += 21
	}
}

func (g *guia) texto(t string) {
	p := g.espaco(16, nil)
	if t[0] == ' ' { // continua a linha de cima
		t = t[2:]
	} else {
		g.retangulo(p, 11, p.y+7, 3, 3, corOuro)
	}
	g.escrever(p, 20, p.y, g.l.letras(t), corTexto, false)
	p.y += 16
}

// loja lista os itens e os preços. Na loja comum, os itens chegam conforme as insígnias.
func (g *guia) loja(nome string, lista int) {
	type venda struct{ item, insignias int }
	var v []venda
	depois := func(p *pagina, y int) { g.escrever(p, larguraGuia-8, y, g.l.letras("Preço"), corSuave, true) }
	if lista < 0 {
		const comum, n = 0x020FBF22, 19
		precisa := []int{0, 0, 1, 3, 5, 7, 8}
		for i := 0; i < n; i++ {
			o := comum - inicioProg + i*4
			v = append(v, venda{int(le16(g.prog, o)), precisa[le16(g.prog, o+2)]})
		}
	} else {
		const listas = 0x0210FA3C
		for o := int(le32(g.prog, listas-inicioProg+lista*4)) - inicioProg; le16(g.prog, o) != 0xFFFF; o += 2 {
			v = append(v, venda{int(le16(g.prog, o)), 0})
		}
	}
	cab := g.secao(nome, depois)
	cab(g.espaco(21+30, nil))
	ultima := 0
	for i := 0; i < 9; i++ { // em ordem de insígnias
		for _, x := range v {
			if x.insignias != i {
				continue
			}
			if i != ultima {
				ultima = i
				p := g.espaco(32, cab)
				t := "Com " + strconv.Itoa(i) + " insígnias"
				if i == 1 {
					t = "Com 1 insígnia"
				}
				g.escrever(p, 10, p.y, g.l.letras(t), corSuave, false)
				p.y += 15
			}
			p := g.espaco(15, cab)
			nome := g.itens[x.item]
			g.escrever(p, 10, p.y, nome, corTexto, false)
			if d, err := narc(g.precos, g.arquivoItem(x.item)); err == nil && len(d) > 2 {
				g.escrever(p, larguraGuia-8, p.y, g.l.letras("$"+strconv.Itoa(int(le16(d, 0)))), corVerde, true)
			}
			p.y += 15
		}
	}
	g.paginas[len(g.paginas)-1].y += 6
}

// arquivoItem: os itens têm uma tabela que diz onde estão os dados de cada um.
func (g *guia) arquivoItem(i int) int {
	const tabela = 0x02100194 // {dados, figura, cores, geração 3}, 8 bytes por item
	return int(le16(g.prog, tabela-inicioProg+i*8))
}

// bicho é um Pokémon e quando (ou com o que) ele aparece; a chance é a maior entre as vezes.
type bicho struct {
	especie, chance int
	quando          [3]bool
}

func somar(l []bicho, especies []int, chances []int, qual int) []bicho {
	total := map[int]int{}
	for i, e := range especies {
		if e < 1 || e > 493 {
			continue
		}
		total[e] += chances[i]
		achou := false
		for k := range l {
			if l[k].especie == e {
				l[k].quando[qual], achou = true, true
			}
		}
		if !achou {
			b := bicho{especie: e}
			b.quando[qual] = true
			l = append(l, b)
		}
	}
	for k := range l {
		l[k].chance = max(l[k].chance, total[l[k].especie])
	}
	return l
}

var coresSinais = [3]byte{corManha, corDia, corNoite}

func (g *guia) bichos(nome string, l []bicho, sinais ...string) {
	if len(l) == 0 {
		return
	}
	cab := g.secao(nome, func(p *pagina, y int) {
		x := larguraGuia - 8
		for i := len(sinais) - 1; i >= 0; i-- {
			t := g.l.letras(sinais[i])
			g.escrever(p, x, y, t, coresSinais[i], true)
			x -= g.l.largura(t) + 6
		}
	})
	cab(g.espaco(21+24, nil))
	for _, b := range l {
		p := g.espaco(24, cab)
		ic := g.icones[b.especie*1024:][:1024]
		for i, c := range ic {
			if y := p.y - 7 + i/32; c != 0 && y >= 0 && y < alturaGuia {
				p.pontos[y*larguraGuia+4+i%32] = c
			}
		}
		g.escrever(p, 40, p.y+4, g.pokemon[b.especie], corTexto, false)
		x := larguraGuia - 8
		for i := len(sinais) - 1; i >= 0; i-- {
			cor := byte(corLinha)
			if b.quando[i] {
				cor = coresSinais[i]
			}
			t := g.l.letras(strings.ToUpper(sinais[i][:1]))
			g.escrever(p, x, p.y+4, t, cor, true)
			x -= g.l.largura(t) + 3
		}
		g.escrever(p, x-2, p.y+4, g.l.letras(fmt.Sprintf("%d%%", min(100, b.chance))), corSuave, true)
		p.y += 24
	}
	g.paginas[len(g.paginas)-1].y += 5
}

// selvagens junta o que aparece em todos os andares ou partes de um lugar.
func (g *guia) selvagens(mapas []int) {
	var mato, agua, pesca, pedras, arvores []bicho
	chMato, chAgua, chPedra := []int{20, 20, 10, 10, 10, 10, 5, 5, 4, 4, 1, 1}, []int{60, 30, 5, 4, 1}, []int{90, 10}
	chVara := []int{60, 30, 5, 4, 1}
	chArvore := []int{50, 15, 15, 10, 5, 5}
	vistos := map[int]bool{}
	for _, m := range mapas {
		if t, err := narc(g.arvores, m); err == nil && len(t) >= 76 && (le16(t, 0) > 0 || le16(t, 2) > 0) {
			for grupo := 0; grupo < 3; grupo++ {
				if grupo < 2 && le16(t, 0) == 0 || grupo == 2 && le16(t, 2) == 0 {
					continue
				}
				var e []int
				for k := 0; k < 6; k++ {
					e = append(e, int(le16(t, 4+grupo*24+k*4)))
				}
				arvores = somar(arvores, e, chArvore, 0)
			}
		}
		banco := int(g.prog[tabelaMapas-inicioProg+m*24])
		if banco == 255 || vistos[banco] {
			continue
		}
		vistos[banco] = true
		b, err := narc(g.encontros, banco)
		if err != nil || len(b) != 196 {
			continue
		}
		ler := func(ini, n, passo int) (e []int) {
			for k := 0; k < n; k++ {
				e = append(e, int(le16(b, ini+k*passo)))
			}
			return
		}
		if b[0] > 0 {
			for q := 0; q < 3; q++ {
				mato = somar(mato, ler(0x14+q*24, 12, 2), chMato, q)
			}
		}
		if b[1] > 0 {
			agua = somar(agua, ler(0x66, 5, 4), chAgua, 0)
		}
		if b[2] > 0 {
			pedras = somar(pedras, ler(0x7A, 2, 4), chPedra, 0)
		}
		for q := 0; q < 3; q++ {
			if b[3+q] > 0 {
				pesca = somar(pesca, ler(0x82+q*20, 5, 4), chVara, q)
			}
		}
	}
	g.bichos("Andando", mato, "manhã", "dia", "noite")
	g.bichos("Surfando", agua)
	g.bichos("Pescando", pesca, "velha", "boa", "super")
	g.bichos("Quebrando pedras", pedras)
	g.bichos("Cabeçada nas árvores", arvores)
}

// lugar monta as páginas de um ponto do mapa do Pokégear.
func (g *guia) lugar(mapa int) []*pagina {
	g.paginas = nil
	cab := func(m int) []byte { return g.prog[tabelaMapas-inicioProg+m*24:][:24] }
	grupo := int(cab(mapa)[18])
	for i, gr := range append([]int{grupo}, vizinhos[grupo]...) {
		if gr >= len(g.nomes) {
			continue
		}
		var mapas []int
		for m := 0; m < nMapas; m++ {
			if int(cab(m)[18]) == gr {
				mapas = append(mapas, m)
			}
		}
		g.titulo = g.nomes[gr]
		quantas := len(g.paginas)
		p := g.folha()
		if i == 0 {
			for _, t := range notas[mapa] {
				g.texto(t)
			}
			p.y += 4
		}
		g.selvagens(mapas)
		for _, m := range mapas {
			prog := int(le16(cab(m), 6))
			for k, l := range lojas[prog] {
				nome := nomeLoja[prog]
				switch {
				case l < 0:
					nome = "Loja"
				case l == 29:
					nome += ", depois"
				case nome == "" && k > 0 || nome == "Vendedor" && k > 0:
					nome = "Loja: outro balcão"
				case nome == "":
					nome = "Loja"
				}
				g.loja(nome, l)
			}
		}
		if len(g.paginas) == quantas+1 && p.y <= 34 { // nada a dizer
			if i == 0 {
				g.escrever(p, 10, 34, g.l.letras("Sem Pokémon selvagens"), corSuave, false)
			} else {
				g.paginas = g.paginas[:quantas]
			}
		}
	}
	if n := len(g.paginas); n > 1 {
		for i, p := range g.paginas {
			g.escrever(p, larguraGuia-8, 6, g.l.letras(fmt.Sprintf("R: %d/%d", i+1, n)), corSuave, true)
		}
	}
	return g.paginas
}

// encolher guarda a página como pares de quantidade e cor.
func (p *pagina) encolher() (b []byte) {
	for i := 0; i < len(p.pontos); {
		n := 1
		for i+n < len(p.pontos) && n < 255 && p.pontos[i+n] == p.pontos[i] {
			n++
		}
		b = append(b, byte(n), p.pontos[i])
		i += n
	}
	return
}

func novoGuia(r *romDS, prog []byte) (g *guia, paleta []byte, err error) {
	g = &guia{prog: prog}
	if g.l, err = novoLetreiro(r); err != nil {
		return nil, nil, err
	}
	for _, x := range []struct {
		d *[][]int
		n int
	}{{&g.itens, textosItens}, {&g.pokemon, textosPkmn}, {&g.nomes, textosLugares}} {
		if *x.d, err = g.l.lista(x.n); err != nil {
			return nil, nil, err
		}
	}
	for _, x := range []struct {
		d *[]byte
		p [3]string
	}{{&g.encontros, [3]string{"0", "3", "7"}}, {&g.arvores, [3]string{"2", "5", "2"}}, {&g.precos, [3]string{"0", "1", "7"}}} {
		if *x.d, err = r.achar("a", x.p[0], x.p[1], x.p[2]); err != nil {
			return nil, nil, err
		}
	}
	if g.icones, paleta, err = iconesDosPokemon(r); err != nil {
		return nil, nil, err
	}
	for i, c := range coresGuia {
		binary.LittleEndian.PutUint32(paleta[i*4:], c)
	}
	return g, paleta, nil
}
