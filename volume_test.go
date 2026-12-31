package main

import (
	"testing"
	"time"
)

// O RetroArch anda de 0,5 em 0,5 dB; cada toque do usuário tem de valer 5 pontos.
func TestVolume(t *testing.T) {
	v := novoVolume(100)
	anda := func(d float64) bool { return v.mudou(v.atual + d) }
	chega := func() {
		for i := 0; v.atual != v.alvo; i++ {
			d := 0.5
			if v.alvo < v.atual {
				d = -0.5
			}
			if i > 200 || anda(d) {
				t.Fatalf("não chegou ao alvo: %+v", v)
			}
		}
	}
	for p := 95; p >= 0; p -= 5 {
		if !anda(-0.5) || v.pct != p {
			t.Fatalf("esperava %d: %+v", p, v)
		}
		chega()
	}
	if anda(-0.5); v.pct != 0 {
		t.Error("passou de 0")
	}
	chega()
	for p := 5; p <= 100; p += 5 {
		if !anda(0.5) || v.pct != p {
			t.Fatalf("esperava %d: %+v", p, v)
		}
		chega()
	}
	if anda(0.5); v.pct != 100 || v.alvo != 0 {
		t.Error("passou de 100")
	}
	if d := dbDoVolume(50); d != -6 {
		t.Errorf("50%% = %v dB", d)
	}
}

func TestLugarDaSelecao(t *testing.T) {
	s := selecao{X: 240, Topo: 10, Base: 98, L: 430, A: 500}
	if x, y, l, a := s.lugar(1920, 1080); x != 240 || y != 104 || l != 430 || a != 500 {
		t.Error("embaixo do botão:", x, y, l, a)
	}
	s.X, s.Topo, s.Base = 1700, 900, 960
	if x, y, _, a := s.lugar(1920, 1080); x != 1484 || y+a != 894 {
		t.Error("em cima do botão:", x, y, a)
	}
}

// Uma falha isolada não pode desligar o som em tempo real para sempre.
func TestNucleoProprio(t *testing.T) {
	a := &App{}
	a.nucleoDS(t.TempDir(), "oficial")
	dir := t.TempDir()
	proprio := func() bool { return a.nucleoDS(dir, "oficial") != "oficial" }
	if !proprio() || !a.conferirNucleo(true, 5*time.Second) || !proprio() {
		t.Error("uma falha já trocou o núcleo")
	}
	if !a.conferirNucleo(true, 5*time.Second) || proprio() {
		t.Error("duas falhas seguidas deveriam abrir com o oficial")
	}
	a = &App{}
	proprio()
	a.conferirNucleo(false, 2*time.Minute)
	a.conferirNucleo(true, time.Second)
	a.conferirNucleo(true, time.Second)
	if proprio() {
		t.Error("deveria usar o oficial nesta vez")
	}
	a.falhasSeguidas = 0
	if !proprio() {
		t.Error("um núcleo que já rodou bem merece nova chance")
	}
}
