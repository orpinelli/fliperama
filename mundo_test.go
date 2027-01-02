package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"testing"
)

// Um triângulo mais alto cobre o mais baixo, qualquer que seja a ordem, e sobe na tela.
func TestDesenhoDeCima(t *testing.T) {
	quadrado := func(alt float64, r, g float64) []triangulo {
		v := func(x, z float64) vertice { return vertice{x: x, y: alt, z: z, r: r, g: g, a: 1} }
		return []triangulo{{v: [3]vertice{v(0, 0), v(4, 0), v(4, 4)}}, {v: [3]vertice{v(0, 0), v(4, 4), v(0, 4)}}}
	}
	for _, primeiroAlto := range []bool{true, false} {
		tl := novaTela(40, 40)
		alto, baixo := quadrado(1, 1, 0), quadrado(0, 0, 1)
		if primeiroAlto {
			tl.pintar(alto, 0, 0, 10)
			tl.pintar(baixo, 0, 0, 10)
		} else {
			tl.pintar(baixo, 0, 0, 10)
			tl.pintar(alto, 0, 0, 10)
		}
		// o alto subiu 7 pontos: no meio aparece ele; na beira de baixo, o outro
		if c := tl.cor[20*40+20]; c != 0xFFFF0000 {
			t.Errorf("no meio: %x", c)
		}
		if c := tl.cor[38*40+20]; c != 0xFF00FF00 {
			t.Errorf("embaixo: %x", c)
		}
	}
}

func TestPaginaEncolhida(t *testing.T) {
	p := &pagina{pontos: make([]byte, larguraGuia*alturaGuia)}
	for i := 300; i < 900; i++ {
		p.pontos[i] = byte(i / 7)
	}
	b, n := p.encolher(), 0
	for i := 0; i < len(b); i += 2 {
		for k := 0; k < int(b[i]); k, n = k+1, n+1 {
			if p.pontos[n] != b[i+1] {
				t.Fatalf("ponto %d mudou", n)
			}
		}
	}
	if n != len(p.pontos) {
		t.Fatalf("%d pontos", n)
	}
}

// Só roda com uma cópia do jogo: FLIPERAMA_ROM_TESTE=caminho go test -run MundoInteiro .
func TestMundoInteiro(t *testing.T) {
	rom := os.Getenv("FLIPERAMA_ROM_TESTE")
	if rom == "" {
		t.Skip("sem o jogo")
	}
	b, err := mundoDaROM(rom, nil)
	if err != nil || len(b) < 10<<20 {
		t.Fatal(len(b), err)
	}
	if arq := os.Getenv("FLIPERAMA_MUNDO_TESTE"); arq != "" {
		os.WriteFile(arq, b, 0o644)
	}
	if x, err := mundoDaROM(rom, func(marca []byte) bool { return string(marca) == string(b[:len(marca)]) }); x != nil || err != nil {
		t.Fatal("montou de novo sem precisar", err)
	}
}

// O núcleo que vai junto precisa ler os arquivos que esta versão do Fliperama faz.
func TestNucleoLeOsMapas(t *testing.T) {
	f, err := os.Open("nucleos/melondsds.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	for _, formato := range []string{formatoMundo, "FLMAPA05"} {
		if !bytes.Contains(b, []byte(formato)) {
			t.Errorf("o núcleo não conhece o formato %s", formato)
		}
	}
}

// A linha da tabela das árvores para cada lugar, conforme quantas o mapa tem.
func TestArvores(t *testing.T) {
	if len(tiposDeArvore) != 16 {
		t.Fatal(len(tiposDeArvore), "linhas")
	}
	for _, c := range []struct {
		i, n, algarismo int
		tipo            byte
	}{{0, 1, 1, naRara}, {1, 2, 0, naRara}, {2, 3, 0, emNenhuma}, {0, 4, 0, emNenhuma}, {3, 4, 9, naRara}, {7, 9, 0, naComum}, {4, 5, 9, emNenhuma}} {
		if r := tiposDeArvore[formaDaArvore(c.i, c.n)][c.algarismo]; r != c.tipo {
			t.Errorf("árvore %d de %d, algarismo %d: %d, esperava %d", c.i, c.n, c.algarismo, r, c.tipo)
		}
	}
}
