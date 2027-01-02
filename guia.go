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

const (
	larguraGuia, alturaGuia = 136, 384
	fimGuia                 = alturaGuia - 20 // embaixo fica o número da página
	espacoFonte             = 0x1DD
)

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
	74:  {"Centro Pokémon", "Ginásio: Bugsy (Inseto)", "Kurt: faz Poké Bolas com apricorns"},
	75:  {"Centro Pokémon", "Ginásio: Chuck (Lutador)", "Farmácia"},
	76:  {"Centro Pokémon", "Ginásio: Whitney (Normal)", "Loja de departamentos", "Torre de Rádio", "Vira-Voltorb", "Loja de bicicletas", "Trem para Saffron"},
	77:  {"Centro Pokémon", "Ginásio: Jasmine (Aço)", "Porto: S.S. Aqua", "Farol"},
	78:  {"Centro Pokémon", "Ginásio: Morty (Fantasma)", "Torre do Sino", "Torre Queimada", "Teatro de Dança"},
	87:  {"Centro Pokémon", "Ginásio: Pryce (Gelo)"},
	89:  {"Centro Pokémon", "Ginásio: Clair (Dragão)", "Toca do Dragão"},
	90:  {"Centro Pokémon", "Entrada da Caverna Prata"},
	96:  {"Concurso de insetos: terça, quinta e sábado", "Caminho do Domo Pokéathlon"},
	36:  {"Centro Pokémon"},
	11:  {"Centro Pokémon"},
	18:  {"Centro Pokémon"},
	174: {"Zona de Safári: os Pokémon mudam conforme a área"},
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
	ligas  []liga
}

// liga é um pedaço da página em que se pode clicar: leva a um ponto do mundo ou a um Pokémon.
type liga struct {
	de, ate int
	pokemon bool
	valor   uint32 // x e z, em passos, 16 bits cada; ou a espécie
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
	areas     [][]int // os nomes das áreas do Safári
	figura    int     // o Pokémon no título, se a página for sobre um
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

// quebrar divide um texto em linhas que cabem na largura, sem cortar palavras.
func (g *guia) quebrar(t []int, larg int) (linhas [][]int) {
	ini, corte := 0, -1
	for i := 0; i <= len(t); i++ {
		if i < len(t) && t[i] != espacoFonte {
			continue
		}
		if corte > ini && g.l.largura(t[ini:i]) > larg {
			linhas = append(linhas, t[ini:corte])
			ini = corte + 1
		}
		corte = i
	}
	return append(linhas, t[ini:])
}

// paragrafo escreve com quebra de linha e devolve a altura usada.
func (g *guia) paragrafo(p *pagina, x, y, larg int, t []int, cor byte) int {
	linhas := g.quebrar(t, larg)
	for i, l := range linhas {
		g.escrever(p, x, y+i*14, l, cor, false)
	}
	return len(linhas) * 14
}

// folha começa uma página com o nome do lugar no topo.
func (g *guia) folha() *pagina {
	p := &pagina{pontos: make([]byte, larguraGuia*alturaGuia)}
	for i := range p.pontos {
		p.pontos[i] = corFundo
	}
	x, larg := 8, larguraGuia-14
	if g.figura > 0 {
		g.icone(p, g.figura, 2, -4)
		x, larg = 38, larguraGuia-42
	}
	p.y = max(28, 12+g.paragrafo(p, x, 6, larg, g.titulo, corOuro))
	g.paginas = append(g.paginas, p)
	return p
}

func (g *guia) icone(p *pagina, especie, x, y int) {
	for i, c := range g.icones[especie*1024:][:1024] {
		if v := y + i/32; c != 0 && v >= 0 && v < alturaGuia {
			p.pontos[v*larguraGuia+x+i%32] = c
		}
	}
}

// numerar põe embaixo de cada página qual ela é.
func (g *guia) numerar() []*pagina {
	if n := len(g.paginas); n > 1 {
		for i, p := range g.paginas {
			g.escrever(p, larguraGuia-6, alturaGuia-17, g.l.letras(fmt.Sprintf("página %d/%d", i+1, n)), corSuave, true)
		}
	}
	return g.paginas
}

// lugar para mais alt pontos; se não couber, abre outra página e repete o cabeçalho da seção.
func (g *guia) espaco(alt int, cabecalho func(*pagina)) *pagina {
	p := g.paginas[len(g.paginas)-1]
	if p.y+alt > fimGuia {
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
		g.escrever(p, 8, p.y+1, g.l.letras(nome), corTexto, false)
		if depois != nil {
			depois(p, p.y+1)
		}
		p.y += 21
	}
}

func (g *guia) texto(t string) {
	letras := g.l.letras(t)
	p := g.espaco(len(g.quebrar(letras, larguraGuia-22))*14+2, nil)
	g.retangulo(p, 8, p.y+7, 3, 3, corOuro)
	p.y += g.paragrafo(p, 16, p.y, larguraGuia-22, letras, corTexto) + 2
}

// loja lista os itens e os preços. Na loja comum, os itens chegam conforme as insígnias.
func (g *guia) loja(nome string, lista int) {
	type venda struct{ item, insignias int }
	var v []venda
	depois := func(p *pagina, y int) { g.escrever(p, larguraGuia-6, y, g.l.letras("Preço"), corSuave, true) }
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
				g.escrever(p, 8, p.y, g.l.letras(t), corSuave, false)
				p.y += 15
			}
			var preco []int
			if d, err := narc(g.precos, g.arquivoItem(x.item)); err == nil && len(d) > 2 {
				preco = g.l.letras("$" + strconv.Itoa(int(le16(d, 0))))
			}
			nome, larg := g.itens[x.item], larguraGuia-18-g.l.largura(preco)
			p := g.espaco(len(g.quebrar(nome, larg))*14+1, cab)
			g.escrever(p, larguraGuia-6, p.y, preco, corVerde, true)
			p.y += g.paragrafo(p, 8, p.y, larg, nome, corTexto) + 1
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

// sinais escreve as iniciais de quando (ou com que vara) o Pokémon aparece; as que não valem, apagadas.
func (g *guia) sinais(p *pagina, x, y int, quando [3]bool, nomes []string) {
	for i, n := range nomes {
		cor := byte(corLinha)
		if quando[i] {
			cor = coresSinais[i]
		}
		t := g.l.letras(strings.ToUpper(n[:1]))
		g.escrever(p, x, y, t, cor, false)
		x += g.l.largura(t) + 4
	}
}

// legenda explica as iniciais.
func (g *guia) legenda(p *pagina, nomes []string) {
	x := 8
	for i, n := range nomes {
		t := g.l.letras(n)
		g.escrever(p, x, p.y-2, t, coresSinais[i], false)
		x += g.l.largura(t) + 7
	}
	p.y += 13
}

func (g *guia) bichos(nome string, l []bicho, nomes ...string) {
	if len(l) == 0 {
		return
	}
	alt := 24
	if len(nomes) > 0 {
		alt = 30
	}
	secao := g.secao(nome, nil)
	cab := func(p *pagina) {
		secao(p)
		if len(nomes) > 0 {
			g.legenda(p, nomes)
		}
	}
	cab(g.espaco(34+alt, nil))
	for _, b := range l {
		p := g.espaco(alt, cab)
		g.icone(p, b.especie, 2, p.y-7+(alt-24)/2)
		g.escrever(p, 36, p.y+4-(alt-24)/2, g.pokemon[b.especie], corTexto, false)
		g.escrever(p, larguraGuia-6, p.y+4-(alt-24)/2, g.l.letras(fmt.Sprintf("%d%%", min(100, b.chance))), corSuave, true)
		if len(nomes) > 0 {
			g.sinais(p, 36, p.y+14, b.quando, nomes)
		}
		p.ligas = append(p.ligas, liga{p.y, p.y + alt, true, uint32(b.especie)})
		p.y += alt
	}
	g.paginas[len(g.paginas)-1].y += 5
}

// selvagens junta o que aparece em todos os andares ou partes de um lugar.
func (g *guia) selvagens(mapas []int) {
	var v vida
	for _, m := range mapas {
		g.somarVida(&v, m)
	}
	g.bichos("Andando", v.mato, dias...)
	g.bichos("Surfando", v.agua)
	g.bichos("Pescando", v.pesca, varas...)
	g.bichos("Quebrando pedras", v.pedras)
	g.bichos("Cabeçada na árvore", v.todasArvores())
}

// lugar monta as páginas de um ponto do mapa do Pokégear.
func (g *guia) lugar(mapa int) []*pagina {
	g.paginas, g.figura = nil, 0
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
		vazio := p.y + 4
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
		if len(g.paginas) == quantas+1 && p.y <= vazio { // nada a dizer
			if i == 0 {
				g.paragrafo(p, 8, p.y, larguraGuia-14, g.l.letras("Sem Pokémon selvagens"), corSuave)
			} else {
				g.paginas = g.paginas[:quantas]
			}
		}
	}
	return g.numerar()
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
