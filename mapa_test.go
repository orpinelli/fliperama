package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExpandir(t *testing.T) {
	if o, err := expandir(append([]byte("programa"), 0, 0, 0, 0)); err != nil || len(o) != 12 {
		t.Fatalf("sem compactação, o programa não muda: %q %v", o, err)
	}
	if _, err := expandir([]byte{1, 2, 3, 4}); err == nil {
		t.Fatal("aceitou um programa curto demais")
	}
}

func TestMapaIgnoraOutrosJogos(t *testing.T) {
	p := filepath.Join(t.TempDir(), "jogo.nds")
	rom := make([]byte, 0x4000)
	copy(rom[12:], "ABCD")
	os.WriteFile(p, rom, 0o644)
	if b, err := mapaDaROM(p); b != nil || err != nil {
		t.Fatalf("outro jogo não tem mapa: %d %v", len(b), err)
	}
	// uma ROM quebrada com o código certo não pode derrubar o programa
	copy(rom[12:], "IPKE")
	copy(rom[0x40:], bytes.Repeat([]byte{0x20, 0, 0, 0}, 6))
	os.WriteFile(p, rom, 0o644)
	if b, err := mapaDaROM(p); b != nil || err == nil {
		t.Fatal("aceitou uma ROM quebrada")
	}
	if b, err := mundoDaROM(p, nil); b != nil || err == nil {
		t.Fatal("o mapa grande aceitou uma ROM quebrada")
	}
	a := &App{base: t.TempDir()}
	velho := filepath.Join(a.base, "bios", arquivoMapa)
	os.MkdirAll(filepath.Dir(velho), 0o755)
	os.WriteFile(velho, []byte("x"), 0o644)
	a.prepararMapa(p)
	if existe(velho) {
		t.Fatal("sobrou o mapa de outro jogo")
	}
}
