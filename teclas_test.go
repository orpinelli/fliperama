package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Nenhuma tecla pode acionar duas coisas no mesmo videogame, nem coincidir com um atalho.
func TestTeclasSemRepeticao(t *testing.T) {
	b, _ := arquivos.ReadFile("sistemas.json")
	if !strings.Contains(string(b), `"nds"`) {
		t.Fatal("lista de videogames vazia")
	}
	for _, sis := range []string{"ps1", "ps2", "psp", "vita", "nes", "snes", "n64", "gc", "wii", "wiiu", "gb", "gbc", "gba", "nds", "3ds", "md", "sms", "saturn", "xbox", "pce", "ws"} {
		dono := map[string]string{}
		for _, l := range teclasRetroarch(sis) {
			k, v, _ := strings.Cut(l, " = ")
			v = strings.Trim(v, `"`)
			if v == "nul" {
				continue
			}
			if dono[v] != "" {
				t.Errorf("%s: a tecla %s está em %s e em %s", sis, v, dono[v], k)
			}
			dono[v] = k
		}
	}
	for _, x := range controle("nds").Teclas {
		if len(x.Nome) == 1 && strings.ToLower(x.Nome) != x.Tecla {
			t.Errorf("DS: o botão %s deveria usar a própria letra", x.Nome)
		}
	}
}

func TestTeclasPCSX2(t *testing.T) {
	ini := filepath.Join(t.TempDir(), "PCSX2.ini")
	antigo := "[Pad1]\nCircle = Keyboard/X\nCross = Keyboard/Z\nSquare = Keyboard/A\nL3 = Keyboard/C\nR3 = Keyboard/V\nCross = SDL-0/FaceSouth\n"
	trocarTeclasPCSX2(ini, antigo)
	b, _ := os.ReadFile(ini)
	if s := string(b); !strings.Contains(s, "Cross = Keyboard/X\n") || !strings.Contains(s, "Square = Keyboard/Z\n") || !strings.Contains(s, "Circle = Keyboard/C\n") || !strings.Contains(s, "SDL-0/FaceSouth") {
		t.Fatalf("não trocou: %s", s)
	}
	os.Remove(ini)
	trocarTeclasPCSX2(ini, strings.Replace(antigo, "Keyboard/Z", "Keyboard/P", 1))
	if _, err := os.Stat(ini); err == nil {
		t.Fatal("mexeu em uma configuração que o usuário tinha mudado")
	}
}

func TestSaves(t *testing.T) {
	a := &App{base: t.TempDir(), partida: &partida{sis: "nds", conteudo: "Jogo (BR)"}}
	d := filepath.Join(a.base, "saves", "nds", "estados")
	os.MkdirAll(d, 0o755)
	for _, n := range []string{"Jogo (BR).state", "Jogo (BR).state2", "Jogo (BR).state2.png", "Jogo (BR).state.auto", "Jogo (BR) 2.state5", "Outro.state1"} {
		os.WriteFile(filepath.Join(d, n), []byte("x"), 0o644)
	}
	if l := a.saves(); len(l) != 2 {
		t.Fatalf("esperava 2 saves: %+v", l)
	}
	for n, ok := range map[string]bool{"0": true, "2": true, "5": false, "../1": false, "-1": false} {
		if (a.arquivoSave(n) != "") != ok {
			t.Errorf("save %q", n)
		}
	}
}

func TestOpcoesDS(t *testing.T) {
	a, dir := &App{}, t.TempDir()
	arq := filepath.Join(dir, "config", "melonDS DS", "melonDS DS.opt")
	os.MkdirAll(filepath.Dir(arq), 0o755)
	os.WriteFile(arq, []byte("melonds_screen_layout1 = \"top-bottom\"\r\nmelonds_touch_mode = \"auto\"\r\n"), 0o644)
	a.opcoesNucleo(dir, "nds")
	b, _ := os.ReadFile(arq)
	if s := string(b); strings.Contains(s, "top-bottom") || !strings.Contains(s, "largescreen-top") || !strings.Contains(s, "melonds_touch_mode = \"auto\"") {
		t.Fatal(s)
	}
}
