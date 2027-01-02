package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"
)

// O mapa grande aparece no lugar da tela de cima quando o mapa do Pokégear está aberto: o mundo visto
// de cima e, ao lado, o guia do lugar escolhido (guia.go). Montar leva alguns segundos, então é
// feito uma vez, com o jogo já aberto, e guardado; o núcleo lê o arquivo na primeira vez que precisa.

const arquivoMundo = "fliperama-mundo.bin"

var montandoMundo sync.Mutex

func (a *App) prepararMundo(rom string) {
	montandoMundo.Lock()
	defer montandoMundo.Unlock()
	dest := filepath.Join(a.base, "bios", arquivoMundo)
	inicio := time.Now()
	b, err := mundoDaROM(rom, func(marca []byte) bool {
		f, err := os.Open(dest)
		if err != nil {
			return false
		}
		defer f.Close()
		tem := make([]byte, len(marca))
		_, err = f.Read(tem)
		return err == nil && bytes.Equal(tem, marca)
	})
	if err == nil && b != nil {
		os.MkdirAll(filepath.Dir(dest), 0o755)
		if err = os.WriteFile(dest+".novo", b, 0o644); err == nil {
			os.Remove(dest)
			err = os.Rename(dest+".novo", dest) // o núcleo nunca vê um arquivo pela metade
		}
		a.log("mapa grande pronto em %v, %d MB", time.Since(inicio).Round(time.Millisecond), len(b)>>20)
	}
	if err != nil {
		a.log("mapa grande: %v", err)
	}
}

const (
	passoMundo   = 16 // pontos por passo no maior tamanho, o do próprio jogo
	tamanhos     = 7  // cada um com a metade do anterior; no menor, o mundo inteiro cabe na tela
	ladoLadrilho = 32
	formatoMundo = "FLMUND04" // o mesmo que o núcleo espera (worldmap.cpp)
	versaoMundo  = 4          // muda quando o desenho ou o guia mudarem
)

// mundoDaROM monta o arquivo. Devolve nil se o jogo não for o esperado ou se jaTem disser que não é
// preciso; a marca no começo muda com o conteúdo da ROM.
func mundoDaROM(caminho string, jaTem func(marca []byte) bool) (saida []byte, err error) {
	defer func() {
		if e := recover(); e != nil {
			saida, err = nil, fmt.Errorf("ROM fora do esperado: %v", e)
		}
	}()
	r, err := abrirROM(caminho)
	if r == nil || err != nil {
		return nil, err
	}
	defer r.fechar()
	prog, err := r.programa()
	if err != nil {
		return nil, err
	}
	m, err := lerMundo(r, prog[tabelaMapas-inicioProg:][:nMapas*24])
	if err != nil {
		return nil, err
	}
	g, paleta, err := novoGuia(r, prog)
	if err != nil {
		return nil, err
	}
	soma := sha1.New()
	soma.Write([]byte{versaoMundo})
	for _, b := range [][]byte{m.terreno, m.predios, g.l.textos, g.encontros, g.arvores, g.precos, prog[0xF0000:]} {
		soma.Write(b)
	}
	marca := append([]byte(formatoMundo+"IPKE"), soma.Sum(nil)...)
	if jaTem != nil && jaTem(marca) {
		return nil, nil
	}
	_, tabLugares, err := r.lugares()
	if err != nil {
		return nil, err
	}
	capturas, err := g.capturas(r)
	if err != nil {
		return nil, err
	}
	// cenas: o mundo, no mapa 0, e os lugares que têm um mapa só deles
	var cenas, indices, chaos bytes.Buffer
	d := &deposito{unicos: map[ladrilho]uint32{}}
	cena := func(mapa int) error {
		fundo := coresGuia[corFundo]
		if mapa != 0 {
			fundo = 0xFF000000 // como o próprio jogo em volta das cavernas
		}
		mapas, err := m.ladrilhos(d, fundo)
		if err != nil {
			return err
		}
		binary.Write(&cenas, binary.LittleEndian, []uint32{uint32(mapa), uint32(m.l), uint32(m.a)})
		for _, x := range mapas {
			binary.Write(&cenas, binary.LittleEndian, uint32(indices.Len()))
			indices.Write(x)
		}
		binary.Write(&cenas, binary.LittleEndian, uint32(chaos.Len()))
		binary.Write(&chaos, binary.LittleEndian, m.mapas)
		chao, err := m.chao(g)
		if err != nil {
			return err
		}
		chaos.Write(chao)
		for chaos.Len()&3 != 0 {
			chaos.WriteByte(0)
		}
		return nil
	}
	if err = cena(0); err != nil {
		return nil, err
	}
	pontos, nomesPontos, err := m.esconderijos(g)
	if err != nil {
		return nil, err
	}
	lugar, daqui, err := m.lugarDeCada(g, tabLugares)
	if err != nil {
		return nil, err
	}
	feito := map[int]bool{}
	for i := 0; i < nLugares; i++ {
		mapa := int(le16(tabLugares, i*16))
		matriz := int(le16(m.cabecalhos, mapa*24+4))
		if feito[mapa] || matriz == 0 {
			continue
		}
		feito[mapa] = true
		if err = m.escolher(matriz, mapa); err == nil {
			err = cena(mapa)
		}
		if err != nil {
			return nil, err
		}
	}

	// as espécies que dá para pegar, na ordem da Pokédex
	var especies []int
	for e := range capturas {
		especies = append(especies, e)
	}
	sort.Ints(especies)
	ordem := map[uint32]uint32{}
	for i, e := range especies {
		ordem[uint32(e)] = uint32(i)
	}

	// páginas: uma lista por mapa, na ordem da tabela de lugares
	var lugares, paginas, desenhos, ligas bytes.Buffer
	nPaginas, nLug, nLigas := 0, 0, 0
	guardar := func(ps []*pagina) (primeira, quantas uint16) {
		primeira, quantas = uint16(nPaginas), uint16(len(ps))
		nPaginas += len(ps)
		for _, p := range ps {
			b := p.encolher()
			inicio := uint32(nLigas)
			for _, l := range p.ligas {
				tipo, valor := uint16(0), l.valor
				if l.pokemon {
					i, ok := ordem[valor]
					if !ok {
						continue
					}
					tipo, valor = 1, i
				}
				binary.Write(&ligas, binary.LittleEndian, []uint16{uint16(l.de), uint16(l.ate), tipo, 0, uint16(valor), uint16(valor >> 16)})
				nLigas++
			}
			binary.Write(&paginas, binary.LittleEndian, []uint32{uint32(desenhos.Len()), uint32(len(b)), inicio, uint32(nLigas) - inicio})
			desenhos.Write(b)
		}
		return
	}
	feito = map[int]bool{}
	doGrupo := map[byte][2]uint16{}
	por := func(mapa int, p [2]uint16) {
		feito[mapa] = true
		nLug++
		binary.Write(&lugares, binary.LittleEndian, []uint16{uint16(mapa), p[0], p[1], 0})
	}
	for i := 0; i < nLugares; i++ {
		mapa := int(le16(tabLugares, i*16))
		if feito[mapa] {
			continue
		}
		primeira, quantas := guardar(g.lugar(mapa))
		por(mapa, [2]uint16{primeira, quantas})
		if grupo := m.cabecalhos[mapa*24+18]; doGrupo[grupo][1] == 0 {
			doGrupo[grupo] = [2]uint16{primeira, quantas}
		}
	}
	// o que cerca os caminhos não é de mapa nenhum
	g.paginas, g.figura, g.titulo = nil, 0, g.l.letras("Fora do caminho")
	g.folha()
	g.texto("Não dá para chegar aqui.")
	primeira, quantas := guardar(g.paginas)
	por(0, [2]uint16{primeira, quantas})
	// o que aparece ao clicar no mato, na água, nas árvores ou em outro canto de cada mapa do mundo
	var detalhes bytes.Buffer
	nDetalhes := 0
	for mapa := 0; mapa < nMapas; mapa++ {
		if !daqui[mapa] {
			continue
		}
		if p, ok := doGrupo[m.cabecalhos[mapa*24+18]]; ok && !feito[mapa] {
			por(mapa, p)
		}
	}
	for mapa := 0; mapa < nMapas; mapa++ {
		if !feito[mapa] || mapa == 0 {
			continue
		}
		for tipo := noMato; tipo <= emNenhuma; tipo++ {
			if ps := g.detalhe(mapa, tipo); len(ps) > 0 {
				primeira, quantas := guardar(ps)
				binary.Write(&detalhes, binary.LittleEndian, []uint16{uint16(mapa), uint16(tipo), primeira, quantas})
				nDetalhes++
			}
		}
	}

	// nomes escritos no mapa: o de cada mapa do jogo e o de cada Pokémon
	var nomes, rotulos, bichos, ondes bytes.Buffer
	escrever := func(t []int) (pos, larg uint32) {
		pos, larg = uint32(nomes.Len()), uint32(g.l.largura(t))
		nomes.Write(g.l.desenhar(t))
		return
	}
	nomes.Write(nomesPontos)
	var doNome [256][2]uint32
	for i := range doNome {
		if i < len(g.nomes) {
			doNome[i][0], doNome[i][1] = escrever(g.nomes[i])
		}
	}
	for mapa := 0; mapa < nMapas; mapa++ {
		binary.Write(&rotulos, binary.LittleEndian, doNome[m.cabecalhos[mapa*24+18]])
	}
	a, b := escrever(g.l.letras("Dá para capturar:"))
	binary.Write(&rotulos, binary.LittleEndian, []uint32{a, b})
	var figuras []byte
	for _, e := range especies {
		ps, pts := g.paginasDe(e, capturas[e], lugar)
		primeira, quantas := guardar(ps)
		a, b := escrever(g.pokemon[e])
		binary.Write(&bichos, binary.LittleEndian, []uint16{uint16(e), primeira, quantas, uint16(b)})
		binary.Write(&bichos, binary.LittleEndian, []uint32{a, uint32(ondes.Len() / 8), uint32(len(pts))})
		for _, p := range pts {
			binary.Write(&ondes, binary.LittleEndian, []uint16{uint16(p.mapa), uint16(p.x), uint16(p.z), uint16(p.chao)})
		}
		figuras = append(figuras, g.icones[e*1024:][:1024]...)
	}
	if nPaginas > 65535 {
		return nil, errors.New("páginas demais")
	}
	var arvores []byte
	for _, l := range tiposDeArvore {
		arvores = append(arvores, l[:]...)
	}
	herois, err := desenhoDosHerois(r)
	if err != nil {
		return nil, err
	}
	var soltos []byte // figuras dos lendários que andam pelo mapa
	for _, e := range []int{243, 244, 380, 381} {
		for _, c := range g.icones[e*1024:][:1024] {
			cor := uint32(0)
			if c != 0 {
				cor = le32(paleta, int(c)*4) | 0xFF000000
			}
			soltos = binary.LittleEndian.AppendUint32(soltos, cor)
		}
	}
	const tamCab = 32 + 32*4
	pos := uint32(tamCab)
	secao := func(n int) uint32 { x := pos; pos += uint32(n+3) &^ 3; return x }
	partes := [][]byte{paleta, lugares.Bytes(), paginas.Bytes(), desenhos.Bytes(), cenas.Bytes(), indices.Bytes(), d.pontos.Bytes(), herois, soltos, pontos, nomes.Bytes(),
		detalhes.Bytes(), ligas.Bytes(), chaos.Bytes(), rotulos.Bytes(), bichos.Bytes(), ondes.Bytes(), figuras, arvores}
	campos := []uint32{passoMundo, uint32(cenas.Len() / 44), larguraGuia, alturaGuia, uint32(nLug), uint32(nPaginas), uint32(len(d.unicos)), uint32(len(pontos) / 12),
		uint32(nDetalhes), uint32(nLigas), nMapas, uint32(len(especies)), uint32(ondes.Len() / 8)}
	for _, x := range partes {
		campos = append(campos, secao(len(x)))
	}
	var s bytes.Buffer
	s.Grow(int(pos))
	s.Write(marca)
	binary.Write(&s, binary.LittleEndian, campos)
	for _, x := range partes {
		s.Write(x)
		for s.Len()&3 != 0 {
			s.WriteByte(0)
		}
	}
	return s.Bytes(), nil
}

type ladrilho [ladoLadrilho * ladoLadrilho]uint16

// deposito guarda uma vez só os quadrados que se repetem.
type deposito struct {
	unicos map[ladrilho]uint32
	pontos bytes.Buffer
}

func (d *deposito) guardar(l ladrilho) uint32 {
	if k, ok := d.unicos[l]; ok {
		return k
	}
	k := uint32(len(d.unicos))
	d.unicos[l] = k
	binary.Write(&d.pontos, binary.LittleEndian, l[:])
	return k
}

// ladrilhos desenha o mundo em cada tamanho e o divide em quadrados de 32x32 pontos (RGB565).
func (m *mundo) ladrilhos(d *deposito, fundo uint32) (mapas [tamanhos][]byte, err error) {
	n := m.l * m.a
	formas := make([][]triangulo, n)
	for i := range formas {
		if formas[i], err = m.bloco(i); err != nil {
			return mapas, err
		}
	}
	const lado = passoMundo * 32
	prontos := make([][tamanhos][]uint16, n)
	// no meio das florestas e do mar, os blocos são todos iguais: desenha um de cada
	igual, primeiro := map[string]int{}, make([]int, n)
	for i := range formas {
		x, z := i%m.l, i/m.l
		chave := ""
		for dz := -1; dz <= 2; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if a, b := x+dx, z+dz; a >= 0 && a < m.l && b >= 0 && b < m.a {
					k := b*m.l + a
					p, t := m.area(k)
					chave += fmt.Sprint(m.blocos[k], m.alturas[k], p, t)
				}
				chave += ";"
			}
		}
		if _, ok := igual[chave]; !ok {
			igual[chave] = i
		}
		primeiro[i] = igual[chave]
	}
	fila := make(chan int)
	var espera sync.WaitGroup
	falhas := make(chan any, n)
	for k := 0; k < max(1, min(8, runtime.NumCPU()/2)); k++ {
		espera.Add(1)
		go func() {
			defer espera.Done()
			desenhar := func(i int) {
				defer func() { // uma textura estranha não pode derrubar o Fliperama
					if e := recover(); e != nil {
						falhas <- e
					}
				}()
				x, z := i%m.l, i/m.l
				t := novaTela(lado, lado)
				for q := range t.cor {
					t.cor[q] = fundo
				}
				tem := false
				for dz := -1; dz <= 2; dz++ {
					for dx := -1; dx <= 1; dx++ {
						if a, b := x+dx, z+dz; a >= 0 && a < m.l && b >= 0 && b < m.a && formas[b*m.l+a] != nil {
							tem = tem || dx == 0 && dz == 0
							t.pintar(formas[b*m.l+a], float64(x*32), float64(z*32), passoMundo)
						}
					}
				}
				if tem {
					for k := range prontos[i] {
						prontos[i][k] = t.reduzir(1 << k)
					}
				}
			}
			for i := range fila {
				desenhar(i)
			}
		}()
	}
	for i := range formas {
		if primeiro[i] == i {
			fila <- i
		}
	}
	close(fila)
	espera.Wait()
	select {
	case e := <-falhas:
		return mapas, fmt.Errorf("desenho do mapa: %v", e)
	default:
	}
	for i, k := range primeiro {
		prontos[i] = prontos[k]
	}

	var vazio ladrilho
	for i := range vazio {
		vazio[i] = rgb565(fundo)
	}
	for k := range mapas {
		pontos := lado >> k
		// junta a cena inteira e corta; nos tamanhos menores, um quadrado pega vários blocos
		l, a := (m.l*pontos+ladoLadrilho-1)/ladoLadrilho, (m.a*pontos+ladoLadrilho-1)/ladoLadrilho
		mapas[k] = make([]byte, l*a*4)
		for j := 0; j < l*a; j++ {
			quadro := vazio
			for y := 0; y < ladoLadrilho; y++ {
				py := j/l*ladoLadrilho + y
				for x := 0; x < ladoLadrilho; {
					px := j%l*ladoLadrilho + x
					n := min(ladoLadrilho-x, pontos-px%pontos)
					if px < m.l*pontos && py < m.a*pontos {
						if b := prontos[py/pontos*m.l+px/pontos][k]; b != nil {
							copy(quadro[y*ladoLadrilho+x:][:n], b[py%pontos*pontos+px%pontos:])
						}
					}
					x += n
				}
			}
			binary.LittleEndian.PutUint32(mapas[k][j*4:], d.guardar(quadro))
		}
	}
	return mapas, nil
}

// esconderijos escolhe, em cada rota, onde mostrar um Pokémon que anda solto por ela: o mato mais perto
// do meio de todo o mato dali. Cada ponto traz o mapa, a posição em passos e o nome da rota.
func (m *mundo) esconderijos(g *guia) (pontos, nomes []byte, err error) {
	type lugar struct{ x, z, bloco int }
	mato := map[int][]lugar{}
	for i, mapa := range m.mapas {
		if m.blocos[i] == semBloco || int(mapa) >= nMapas {
			continue
		}
		b, err := narc(m.terreno, int(m.blocos[i]))
		if err != nil {
			return nil, nil, err
		}
		chao := b[20+int(le16(b, 18)):]
		for q := 0; q < 1024; q++ {
			if tipo := chao[q*2]; tipo == 2 || tipo == 3 { // mato baixo e alto
				mato[int(mapa)] = append(mato[int(mapa)], lugar{i%m.l*32 + q%32, i/m.l*32 + q/32, i})
			}
		}
	}
	for mapa := 0; mapa < nMapas; mapa++ {
		l := mato[mapa]
		grupo := int(m.cabecalhos[mapa*24+18])
		if len(l) == 0 || grupo >= len(g.nomes) {
			continue
		}
		sx, sz := 0, 0
		for _, p := range l {
			sx, sz = sx+p.x, sz+p.z
		}
		melhor, perto := l[0], math.MaxInt
		for _, p := range l {
			dx, dz := p.x*len(l)-sx, p.z*len(l)-sz
			if d := dx*dx + dz*dz; d < perto {
				melhor, perto = p, d
			}
		}
		// o que é alto sobe no desenho
		ts, err := m.bloco(melhor.bloco)
		if err != nil {
			return nil, nil, err
		}
		z := float64(melhor.z) - altura(ts, float64(melhor.x)+.5, float64(melhor.z)+.5)*inclinacao
		nome := g.nomes[grupo]
		for _, v := range []int{mapa, melhor.x, max(0, int(z)), g.l.largura(nome)} {
			pontos = binary.LittleEndian.AppendUint16(pontos, uint16(v))
		}
		pontos = binary.LittleEndian.AppendUint32(pontos, uint32(len(nomes)))
		nomes = append(nomes, g.l.desenhar(nome)...)
	}
	return pontos, nomes, nil
}

// lugarDeCada descobre onde mostrar cada mapa do jogo: no mato, na água ou nas árvores dele, se fizer
// parte do mundo; senão, na entrada. Devolve também quais fazem parte.
func (m *mundo) lugarDeCada(g *guia, tabLugares []byte) (func(mapa, tipo int) (x, z int, ok bool), map[int]bool, error) {
	chao, err := m.chao(g)
	if err != nil {
		return nil, nil, err
	}
	daqui := map[int]bool{}
	passos := map[[2]int][][2]int{}
	for i, c := range chao {
		x, z := i%(m.l*32), i/(m.l*32)
		mapa := int(m.mapas[z/32*m.l+x/32])
		if mapa >= nMapas || m.blocos[z/32*m.l+x/32] == semBloco {
			continue
		}
		daqui[mapa] = true
		tipo := 0
		switch {
		case c == chaoMato:
			tipo = noMato
		case c == chaoAgua:
			tipo = naAgua
		case c >= chaoFormas:
			tipo = naComum
		}
		passos[[2]int{mapa, tipo}] = append(passos[[2]int{mapa, tipo}], [2]int{x, z})
	}
	meio := map[[2]int][2]int{}
	for k, l := range passos {
		sx, sz := 0, 0
		for _, p := range l {
			sx, sz = sx+p[0], sz+p[1]
		}
		sx, sz = sx/len(l), sz/len(l)
		perto := math.MaxInt
		for _, p := range l {
			if d := (p[0]-sx)*(p[0]-sx) + (p[1]-sz)*(p[1]-sz); d < perto {
				meio[k], perto = p, d
			}
		}
	}
	cabecalhos := m.cabecalhos
	return func(mapa, tipo int) (int, int, bool) {
		if tipo > naComum {
			tipo = naComum
		}
		if daqui[mapa] {
			for _, t := range []int{tipo, 0, noMato, naAgua, naComum} {
				if p, ok := meio[[2]int{mapa, t}]; ok {
					return p[0], p[1], true
				}
			}
		}
		grupo := int(cabecalhos[mapa*24+18])
		for i := 0; i < nLugares; i++ { // o lugar no mapa do Pokégear
			l := tabLugares[i*16:]
			outro := int(cabecalhos[int(le16(l, 0))*24+18])
			if outro == grupo || slices.Contains(vizinhos[outro], grupo) {
				return int(l[2])*32 + int(l[4]&15)*16, (int(l[3])-2)*32 + int(l[4]>>4)*16, true
			}
		}
		if bits := le16(cabecalhos, mapa*24+2); bits>>4&63 != 0 || bits>>10 != 0 {
			return int(bits>>4&63)*32 + 16, int(bits>>10)*32 + 16, true
		}
		return 0, 0, false
	}, daqui, nil
}

// altura é a do ponto mais alto do terreno em um lugar.
func altura(ts []triangulo, x, z float64) float64 {
	alta := 0.0
	for _, t := range ts {
		a, b, c := t.v[0], t.v[1], t.v[2]
		area := (b.x-a.x)*(c.z-a.z) - (c.x-a.x)*(b.z-a.z)
		if math.Abs(area) < 1e-6 {
			continue
		}
		p := ((x-a.x)*(c.z-a.z) - (c.x-a.x)*(z-a.z)) / area
		q := ((b.x-a.x)*(z-a.z) - (x-a.x)*(b.z-a.z)) / area
		if p >= 0 && q >= 0 && p+q <= 1 {
			alta = max(alta, a.y+(b.y-a.y)*p+(c.y-a.y)*q)
		}
	}
	return alta
}

// desenhoDosHerois separa os passos do personagem: o menino e a menina, virados para cima, para baixo,
// para a esquerda e para a direita, com quatro quadros de 32x32 cada (ARGB).
func desenhoDosHerois(r *romDS) ([]byte, error) {
	pacote, err := r.achar("a", "0", "8", "1")
	if err != nil {
		return nil, err
	}
	var s []byte
	for i, nome := range []string{"hero", "heroine"} {
		b, err := narc(pacote, 69+i)
		if err != nil {
			return nil, err
		}
		t, err := lerTexturas(b)
		if err != nil {
			return nil, err
		}
		for q := 1; q <= 16; q++ {
			m := t.imagem(fmt.Sprintf("%s.%d", nome, q), nome)
			if m == nil || m.l != 32 || m.a != 32 {
				return nil, errors.New("desenho do personagem fora do lugar")
			}
			for _, c := range m.cor {
				s = binary.LittleEndian.AppendUint32(s, c)
			}
		}
	}
	return s, nil
}

func rgb565(c uint32) uint16 { return uint16(c>>19&31<<11 | c>>10&63<<5 | c>>3&31) }

// reduzir junta quadrados de n x n pontos na média deles.
func (t *tela) reduzir(n int) []uint16 {
	l, a := t.l/n, t.a/n
	o := make([]uint16, l*a)
	for i := range o {
		var r, g, b uint32
		for k := 0; k < n*n; k++ {
			c := t.cor[(i/l*n+k/n)*t.l+i%l*n+k%n]
			r, g, b = r+c>>16&255, g+c>>8&255, b+c&255
		}
		q := uint32(n * n)
		o[i] = rgb565(r/q<<16 | g/q<<8 | b/q)
	}
	return o
}

// mundo reúne o que é preciso para desenhar o mapa do jogo inteiro (matriz 0).
type mundo struct {
	l, a          int      // em blocos
	mapas, blocos []uint16 // o mapa e o modelo de cada bloco; 0xFFFF é vazio
	alturas       []byte   // dos blocos de enfeite
	terreno       []byte   // pacotes
	predios       []byte
	texTerreno    []byte
	texPredios    []byte
	areas         []byte
	cabecalhos    []byte // tabela de mapas, 24 bytes cada
	matrizes      []byte // pacote
	textos        map[int]*texturas
	formas        map[[2]int][]triangulo
}

const semBloco = 0xFFFF

func lerMundo(r *romDS, cabecalhos []byte) (*mundo, error) {
	m := &mundo{cabecalhos: cabecalhos, textos: map[int]*texturas{}, formas: map[[2]int][]triangulo{}}
	matrizes, err := r.achar("a", "0", "4", "1")
	if err != nil {
		return nil, err
	}
	m.matrizes = matrizes
	if err := m.escolher(0, 0); err != nil {
		return nil, err
	}
	for _, x := range []struct {
		d *[]byte
		p [3]string
	}{{&m.terreno, [3]string{"0", "6", "5"}}, {&m.predios, [3]string{"0", "4", "0"}}, {&m.texTerreno, [3]string{"0", "4", "4"}},
		{&m.texPredios, [3]string{"0", "7", "0"}}, {&m.areas, [3]string{"0", "4", "2"}}} {
		if *x.d, err = r.achar("a", x.p[0], x.p[1], x.p[2]); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// escolher passa a desenhar outra matriz: a 0 é o mundo; as cavernas e florestas têm a delas, e aí
// todos os blocos são do mesmo mapa.
func (m *mundo) escolher(matriz, mapa int) error {
	b, err := narc(m.matrizes, matriz)
	if err != nil {
		return err
	}
	m.l, m.a = int(b[0]), int(b[1])
	n, p := m.l*m.a, 5+int(b[4])
	m.mapas, m.blocos, m.alturas = make([]uint16, n), make([]uint16, n), make([]byte, n)
	if len(b) != p+n*(2+2*int(b[2]&1)+int(b[3]&1)) {
		return errors.New("mapa em formato desconhecido")
	}
	for i := range m.mapas {
		m.mapas[i] = uint16(mapa)
		if b[2] != 0 {
			m.mapas[i] = le16(b, p+i*2)
		}
	}
	if b[2] != 0 {
		p += n * 2
	}
	if b[3] != 0 {
		copy(m.alturas, b[p:])
		p += n
	}
	for i := range m.blocos {
		m.blocos[i] = le16(b, p+i*2)
	}
	return nil
}

func (m *mundo) texturas(pacote []byte, base, n int) *texturas {
	if t, ok := m.textos[base+n]; ok {
		return t
	}
	var t *texturas
	if b, err := narc(pacote, n); err == nil {
		t, _ = lerTexturas(b)
	}
	m.textos[base+n] = t
	return t
}

// area diz as texturas das construções e do terreno do mapa que ocupa o bloco.
func (m *mundo) area(i int) (predios, terreno int) {
	mapa := int(m.mapas[i])
	if mapa == 0xFFFF || mapa*24+24 > len(m.cabecalhos) {
		return 0, 0
	}
	a, err := narc(m.areas, int(m.cabecalhos[mapa*24+1]))
	if err != nil {
		return 0, 0
	}
	return int(le16(a, 0)), int(le16(a, 2))
}

// bloco devolve os triângulos do bloco i, em passos, já no lugar dele no mundo.
func (m *mundo) bloco(i int) ([]triangulo, error) {
	if m.blocos[i] == semBloco {
		return nil, nil
	}
	b, err := narc(m.terreno, int(m.blocos[i]))
	if err != nil {
		return nil, err
	}
	perm, nPredios, nModelo := int(le32(b, 0)), int(le32(b, 4)), int(le32(b, 8))
	p := 16 + 4 + int(le16(b, 18)) + perm
	if le16(b, 16) != 0x1234 || p+nPredios+nModelo > len(b) {
		return nil, errors.New("bloco do mapa em formato desconhecido")
	}
	idPredios, idTerreno := m.area(i)
	x, z := float64(i%m.l*32+16), float64(i/m.l*32+16)
	base := matriz{1. / 16, 0, 0, x, 0, 1. / 16, 0, float64(m.alturas[i]) / 2, 0, 0, 1. / 16, z}
	var saida []triangulo
	juntar := func(ts []triangulo, k matriz) {
		for _, t := range ts {
			for q := range t.v {
				v := &t.v[q]
				v.x, v.y, v.z = k.em(v.x, v.y, v.z)
			}
			saida = append(saida, t)
		}
	}
	ts, err := lerModelo(b[p+nPredios:p+nPredios+nModelo], m.texturas(m.texTerreno, 0, idTerreno))
	if err != nil {
		return nil, err
	}
	juntar(ts, base)
	if m.alturas[i] != 0 && nPredios == 0 { // por baixo dos enfeites altos, para não sobrar um vão
		chao := base
		chao[7] = 0
		juntar(ts, chao)
	}
	for q := p; q+48 <= p+nPredios; q += 48 {
		id := int(le32(b, q))
		chave := [2]int{id, idPredios}
		forma, ok := m.formas[chave]
		if !ok {
			if f, err := narc(m.predios, id); err == nil {
				forma, _ = lerModelo(f, m.texturas(m.texPredios, 1000, idPredios))
			}
			m.formas[chave] = forma
		}
		giro := float64(le16(b, q+20)) * math.Pi / 32768
		c, s := math.Cos(giro), math.Sin(giro)
		ex, ey, ez := fx(le32(b, q+28)), fx(le32(b, q+32)), fx(le32(b, q+36))
		juntar(forma, base.vezes(matriz{c * ex, 0, s * ez, fx(le32(b, q+4)), 0, ey, 0, fx(le32(b, q+8)), -s * ex, 0, c * ez, fx(le32(b, q+12))}))
	}
	return saida, nil
}
