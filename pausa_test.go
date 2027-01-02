package main

import (
	"strings"
	"testing"
)

// "Pausar" e "Ocultar" chegam pelo registro do RetroArch, e não podem parecer um pedido de fechar.
func TestLerGravacao(t *testing.T) {
	a, p := &App{base: t.TempDir()}, &partida{}
	passo := func(s string, pausado, oculto bool) {
		t.Helper()
		if r := a.lerGravacao(p, s); p.pausado.Load() != pausado || p.oculto.Load() != oculto || !strings.HasPrefix(r, "[INFO] ") {
			t.Errorf("%q: pausado %v, oculto %v, sobra %q", s, p.pausado.Load(), p.oculto.Load(), r)
		}
	}
	passo("[INFO] [Replay] Slot de Replay: 1\n", true, false)
	passo("[INFO] [Replay] Slot de Replay: 0\n", true, true)
	passo("[INFO] [Replay] Slot de Replay: -1 (Auto)\n", true, false)
	passo("[INFO] [Replay] Slot de Replay: 999\n", true, true)
	passo("[INFO] [Replay] Slot de Replay: -1 (Auto)\n", false, true)
	passo("[INFO] [Replay] Slot de Replay: 0\n", true, true)
	sair := "[ERROR] [Replay] Falha ao carregar o arquivo da gravação..\n"
	if a.lerGravacao(p, sair) != sair {
		t.Error("o pedido de fechar se perdeu")
	}
}

func TestImagemPausa(t *testing.T) {
	c := imagemPausa(40, 20, imagemLuz(10, luzLigado))
	if c.RGBAAt(1, 1).A != 170 || c.RGBAAt(20, 10) != luzLigado {
		t.Error("a pausa não escurece o jogo com o cartão no meio")
	}
}
