package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Nenhuma tecla pode acionar duas coisas no mesmo videogame, nem coincidir com um atalho.
func TestTeclasSemRepeticao(t *testing.T) {
	b, _ := arquivos.ReadFile("sistemas.json")
	if !strings.Contains(string(b), `"nds"`) {
		t.Fatal("lista de videogames vazia")
	}
	for _, sis := range []string{"ps1", "ps2", "psp", "vita", "nes", "snes", "n64", "gc", "wii", "wiiu", "gb", "gbc", "gba", "nds", "3ds", "md", "sms", "saturn", "xbox", "pce", "ws"} {
		dono := map[string]string{}
		for _, l := range teclasRetroarch(controle(sis), atalhosFabrica) {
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
	if s := string(b); strings.Contains(s, "top-bottom") || !strings.Contains(s, "largescreen-top") || !strings.Contains(s, "melonds_mic_input = \"blow\"") || !strings.Contains(s, "melonds_touch_mode = \"auto\"") {
		t.Fatal(s)
	}
}

func TestMudarTecla(t *testing.T) {
	a, err := novoApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.logf.Close()
	tecla := func(sis, bot string) (r string) {
		c := a.controleDe(sis)
		c.cada(func(b string, t *string) {
			if b == bot {
				r = *t
			}
		})
		return
	}
	if err := a.mudarTecla("nds", "a", "k"); err != nil || tecla("nds", "a") != "k" || tecla("snes", "a") != "a" {
		t.Fatal("não mudou só no DS", err)
	}
	if err := a.mudarTecla("nds", "a", "b"); err != nil || tecla("nds", "a") != "b" || tecla("nds", "b") != "k" {
		t.Fatal("não trocou entre si", err)
	}
	if err := a.mudarTecla("nds", "up", "num8"); err != nil || tecla("nds", "up") != "num8" {
		t.Fatal("direcional", err)
	}
	for _, x := range [][3]string{{"nds", "a", "f2"}, {"nds", "zzz", "q"}, {"nds", "a", "\"\nx = 1"}, {"atalhos", "save_state", "a"}, {"atalhos", "nada", "f7"}, {"ps2", "a", "q"}} {
		if a.mudarTecla(x[0], x[1], x[2]) == nil {
			t.Errorf("aceitou %v", x)
		}
	}
	if err := a.mudarTecla("atalhos", "save_state", "f4"); err != nil || a.atalhos()["screenshot"] != "f2" {
		t.Fatal("atalhos não trocaram", err)
	}
	b, _ := novoApp(a.base)
	defer b.logf.Close()
	if b.controleDe("nds").Teclas[1].Tecla != "b" || !b.controleDe("nds").Mudadas {
		t.Fatal("não guardou")
	}
	if a.restaurarTeclas("nds") != nil || a.controleDe("nds").Mudadas {
		t.Fatal("não restaurou")
	}
}

// A imagem do save às vezes ainda está sendo gravada quando o aviso é montado.
func TestCartaoEsperaImagem(t *testing.T) {
	av := medidasAviso{PX: 2, PY: 2, PW: 40, PH: 20, TX: 50, TY: 5, CW: 4, CH: 8, Letras: "0123456789/: "}
	a := &App{base: t.TempDir()}
	d := filepath.Join(a.base, "saves", "nds", "estados")
	os.MkdirAll(d, 0o755)
	os.MkdirAll(a.dirPainel(0), 0o755)
	gravar := func(arq string, w, h int) []byte {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
		os.WriteFile(arq, b.Bytes(), 0o644)
		return b.Bytes()
	}
	gravar(filepath.Join(a.dirPainel(0), "avisofundo.png"), 160, 30)
	gravar(filepath.Join(a.dirPainel(0), "avisoletras.png"), 52, 8)
	p := &partida{sis: "nds", conteudo: "J", aviso: av}
	foto := filepath.Join(d, "J.state1.png")
	inteira := gravar(foto, 768, 384)
	os.WriteFile(foto, inteira[:len(inteira)/2], 0o644)
	if _, err := a.cartaoSalvo(p, foto, time.Now()); err == nil {
		t.Fatal("deveria recusar a imagem pela metade")
	}
	go func() { time.Sleep(250 * time.Millisecond); os.WriteFile(foto, inteira, 0o644) }()
	if _, err := a.cartaoComEspera(p, Save{N: 1}, time.Now()); err != nil {
		t.Fatal(err)
	}
}
