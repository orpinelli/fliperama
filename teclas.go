package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Teclado e controle ficam ligados ao mesmo tempo no jogador 1: vale o que o usuário tocar.
// O controle de PS5 é configurado pelos perfis do próprio RetroArch.

// atalhos do RetroArch que usam letras e atrapalhariam o jogo no teclado
var atalhosOff = strings.Fields(`close_content reset hold_fast_forward toggle_slowmotion hold_slowmotion rewind pause_toggle frame_advance
 state_slot_increase state_slot_decrease record_replay halt_replay save_replay_checkpoint prev_replay_checkpoint
 next_replay_checkpoint replay_slot_decrease disk_eject_toggle disk_next disk_prev shader_toggle shader_hold shader_next shader_prev
 cheat_toggle cheat_index_plus cheat_index_minus recording_toggle streaming_toggle turbo_fire_toggle grab_mouse_toggle game_focus_toggle toggle_fullscreen
 desktop_menu_toggle swap_screens screen_layout_next toggle_vrr_runloop runahead_toggle preempt_toggle video_filter_toggle fps_toggle toggle_statistics ai_service
 netplay_ping_toggle netplay_host_toggle netplay_game_watch netplay_player_chat netplay_fade_chat_toggle overlay_next osk_toggle`)

// Tecla liga um botão do RetroArch ao nome dele no videogame e à tecla do teclado.
type Tecla struct {
	Bot   string `json:"b"`
	Nome  string `json:"n"`
	Tecla string `json:"t"`
}

// Controle é o mapa de um videogame. Sempre que possível, a tecla é a própria letra do botão.
type Controle struct {
	Teclas []Tecla `json:"teclas"`
	// cima, baixo, esquerda e direita; vazio quando o videogame não tem
	Dir     []string `json:"dir"`
	Esq     []string `json:"esq"` // analógico esquerdo
	Dire    []string `json:"dire"`
	Mudadas bool     `json:"mudadas"` // o usuário trocou alguma tecla
}

func setas() []string { return []string{"up", "down", "left", "right"} }
func ijkl() []string  { return []string{"i", "k", "j", "l"} }
func tfgh() []string  { return []string{"t", "g", "f", "h"} }

var (
	botDir  = []string{"up", "down", "left", "right"}
	botEsq  = []string{"l_y_minus", "l_y_plus", "l_x_minus", "l_x_plus"}
	botDire = []string{"r_y_minus", "r_y_plus", "r_x_minus", "r_x_plus"}
)

// atalhos de dentro do jogo, com as teclas de fábrica
var atalhosFabrica = map[string]string{"save_state": "f2", "screenshot": "f4", "volume_down": "f10", "volume_up": "f11", "audio_mute": "f9",
	"toggle_fast_forward": "space", botaoPausa: "f8", "menu_toggle": "f1", "exit_emulator": "escape"}

const chaveAtalhos = "atalhos" // no lugar do videogame, em Dados.Teclas

// reTecla são os nomes de tecla do RetroArch que o usuário pode escolher. F7 fica de fora: é a do
// piloto automático do Pokéathlon, que o núcleo do DS lê direto do teclado.
var reTecla = regexp.MustCompile(`^([a-z]|num[0-9]|keypad[0-9]|f([1-689]|1[0-2])|up|down|left|right|enter|kp_enter|space|backspace|tab|shift|rshift|ctrl|rctrl|insert|del|home|end|pageup|pagedown|comma|period|escape|add|subtract|multiply|divide)$`)

func teclas(s string) []Tecla {
	var l []Tecla
	for _, x := range strings.Fields(s) {
		p := strings.Split(x, ":")
		l = append(l, Tecla{p[0], strings.ReplaceAll(p[1], "_", " "), p[2]})
	}
	return l
}

const (
	inicioSel = " start:Start:enter select:Select:backspace"
	botoesPS  = "x:△:s a:◯:c b:✕:x y:□:z l:L1:q r:R1:w l2:L2:e r2:R2:r l3:L3:v r3:R3:b" + inicioSel
	botoesABX = "x:X:x a:A:a b:B:b y:Y:y l:L:q r:R:w l2:ZL:e r2:ZR:r" + inicioSel
)

func controle(sis string) Controle {
	so := func(t string) Controle { return Controle{Teclas: teclas(t), Dir: setas()} }
	// nestes, o analógico é o principal e fica nas setas
	analogico := func(t string) Controle {
		return Controle{Teclas: teclas(t), Dir: tfgh(), Esq: setas(), Dire: ijkl()}
	}
	switch sis {
	case "ps1", "ps2", "psp", "vita":
		return Controle{Teclas: teclas(botoesPS), Dir: setas(), Esq: ijkl(), Dire: tfgh()}
	case "nds":
		return so("x:X:x a:A:a b:B:b y:Y:y l:L:l r:R:r" + inicioSel + " r3:Trocar_telas:t l3:Microfone:m")
	case "snes":
		return so("x:X:x a:A:a b:B:b y:Y:y l:L:l r:R:r" + inicioSel)
	case "gba":
		return so("a:A:a b:B:b l:L:l r:R:r" + inicioSel)
	case "nes", "gb", "gbc", "ws":
		return so("a:A:a b:B:b" + inicioSel)
	case "3ds", "wiiu":
		return analogico(botoesABX)
	case "xbox":
		return analogico("x:Y:y a:B:b b:A:a y:X:x l:Branco:q r:Preto:w l2:LT:e r2:RT:r" + inicioSel)
	case "n64":
		return analogico("b:A:a y:B:b l2:Z:z l:L:q r:R:w start:Start:enter")
	case "gc":
		return analogico("a:A:a b:B:b x:X:x y:Y:y r:Z:z l2:L:q r2:R:w start:Start:enter")
	case "wii":
		return analogico("a:A:a b:B:b x:C:c y:Z:z r2:Chacoalhar:r l:−:q r:+:w start:1:num1 select:2:num2")
	case "md":
		return so("y:A:a b:B:b a:C:c l:X:x x:Y:y r:Z:z start:Start:enter select:Mode:backspace")
	case "sms":
		return so("b:1:num1 a:2:num2 start:Start:enter")
	case "saturn":
		return so("b:A:a a:B:b r:C:c y:X:x x:Y:y l:Z:z l2:L:q r2:R:w start:Start:enter")
	case "pce":
		return so("a:I:num1 b:II:num2 y:III:num3 x:IV:num4 l:V:num5 r:VI:num6 start:Run:enter select:Select:backspace")
	}
	return so(botoesPS)
}

// cada visita todas as teclas de um videogame, com o nome do botão no RetroArch.
func (c *Controle) cada(f func(bot string, tecla *string)) {
	for i := range c.Teclas {
		f(c.Teclas[i].Bot, &c.Teclas[i].Tecla)
	}
	for _, g := range []struct {
		bots   []string
		teclas []string
	}{{botDir, c.Dir}, {botEsq, c.Esq}, {botDire, c.Dire}} {
		for i := range g.teclas {
			f(g.bots[i], &g.teclas[i])
		}
	}
}

// controleDe aplica ao mapa de fábrica as teclas que o usuário escolheu. Pede a.mu travado.
func (a *App) controleDe(sis string) Controle {
	c := controle(sis)
	m := a.dados.Teclas[sis]
	c.cada(func(bot string, t *string) {
		if v := m[bot]; v != "" && v != *t {
			*t, c.Mudadas = v, true
		}
	})
	return c
}

func (a *App) atalhos() map[string]string {
	r := map[string]string{}
	for k, v := range atalhosFabrica {
		if n := a.dados.Teclas[chaveAtalhos][k]; n != "" {
			v = n
		}
		r[k] = v
	}
	return r
}

var nomeAtalho = map[string]string{"save_state": "Salvar", "screenshot": "Meus saves", "volume_down": "Diminuir o volume", "volume_up": "Aumentar o volume",
	"audio_mute": "Mudo", "toggle_fast_forward": "Acelerar", botaoPausa: "Pausar", "menu_toggle": "Menu do emulador", "exit_emulator": "Fechar o jogo"}

// mudarTecla troca a tecla de um botão. Se ela já era de outro botão do mesmo videogame, os
// dois trocam entre si. Atalhos valem em todos os videogames, então não podem repetir nenhuma.
func (a *App) mudarTecla(sis, bot, tecla string) error {
	if !reTecla.MatchString(tecla) {
		return errors.New("Essa tecla não pode ser usada. Escolha outra.")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	novas := map[string]string{}
	atual := ""
	if sis == chaveAtalhos {
		at := a.atalhos()
		if atual = at[bot]; atual == "" {
			return errors.New("Atalho desconhecido.")
		}
		for _, s := range a.cat.Sistemas {
			if s.Emulador != "retroarch" {
				continue
			}
			c, usada := a.controleDe(s.ID), false
			c.cada(func(_ string, t *string) { usada = usada || *t == tecla })
			if usada {
				return errors.New("Essa tecla já é usada para jogar " + s.Nome + ". Escolha outra.")
			}
		}
		for k, v := range at {
			if v == tecla && k != bot {
				novas[k] = atual
			}
		}
	} else {
		s, ok := a.sistema(sis)
		if !ok || s.Emulador != "retroarch" {
			return errors.New("As teclas desse videogame são definidas no próprio emulador.")
		}
		for k, v := range a.atalhos() {
			if v == tecla {
				return errors.New("Essa tecla já é o atalho \"" + nomeAtalho[k] + "\". Mude o atalho primeiro ou escolha outra.")
			}
		}
		c := a.controleDe(sis)
		c.cada(func(b string, t *string) {
			if b == bot {
				atual = *t
			}
		})
		if atual == "" {
			return errors.New("Botão desconhecido.")
		}
		c.cada(func(b string, t *string) {
			if *t == tecla && b != bot {
				novas[b] = atual
			}
		})
	}
	novas[bot] = tecla
	if a.dados.Teclas == nil {
		a.dados.Teclas = map[string]map[string]string{}
	}
	if a.dados.Teclas[sis] == nil {
		a.dados.Teclas[sis] = map[string]string{}
	}
	for k, v := range novas {
		a.dados.Teclas[sis][k] = v
	}
	a.salvar()
	return nil
}

// restaurarTeclas volta às teclas de fábrica, se nenhuma delas estiver em uso por um atalho.
func (a *App) restaurarTeclas(sis string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	antes := a.dados.Teclas[sis]
	delete(a.dados.Teclas, sis)
	at := map[string]bool{}
	for _, v := range a.atalhos() {
		at[v] = true
	}
	for _, s := range a.cat.Sistemas {
		c, repetida := a.controleDe(s.ID), false
		c.cada(func(_ string, t *string) { repetida = repetida || at[*t] })
		if repetida && s.Emulador == "retroarch" && (sis == s.ID || sis == chaveAtalhos) {
			a.dados.Teclas[sis] = antes
			return errors.New("Uma das teclas de fábrica está em uso por outro atalho ou botão (" + s.Nome + "). Mude-a primeiro.")
		}
	}
	a.salvar()
	return nil
}

func teclasRetroarch(c Controle, atalhos map[string]string) []string {
	var l []string
	for _, n := range atalhosOff {
		l = append(l, fmt.Sprintf(`input_%s = "nul"`, n))
	}
	l = append(l, `input_load_state = "nul"`)
	l = append(l, `input_exit_emulator = "nul"`) // fechar passa pela confirmação do Fliperama (sair.go)
	for _, n := range []string{"save_state", "screenshot", "volume_down", "volume_up", "audio_mute", "toggle_fast_forward", botaoPausa, "menu_toggle"} {
		l = append(l, fmt.Sprintf(`input_%s = "%s"`, n, atalhos[n]))
	}
	l = append(l, fmt.Sprintf(`input_%s = "%s"`, botaoSair, atalhos["exit_emulator"]))
	usa := map[string]string{}
	c.cada(func(b string, t *string) { usa[b] = *t })
	todos := []string{"a", "b", "x", "y", "l", "r", "l2", "r2", "l3", "r3", "start", "select", "turbo"}
	todos = append(append(append(todos, botDir...), botEsq...), botDire...)
	for _, b := range todos {
		if usa[b] == "" {
			usa[b] = "nul"
		}
		l = append(l, fmt.Sprintf(`input_player1_%s = "%s"`, b, usa[b]))
	}
	return l
}

// atalhosControle permite salvar e abrir a lista pelo controle: segurando Create e
// apertando Options (fechar), R1 (salvar) ou L1 (Meus saves). Os números são os do perfil do
// controle de PS4 e PS5 que acompanha o RetroArch.
func atalhosControle(pad string) []string {
	if pad != "ps" { // nos demais, os números variam; ficam as combinações do próprio RetroArch
		return nil
	}
	return []string{`input_enable_hotkey_btn = "8"`, `input_` + botaoSair + `_btn = "9"`, `input_save_state_btn = "5"`, `input_screenshot_btn = "4"`}
}

// comboSair é a combinação de botões com que o próprio RetroArch fecha o jogo: Select + Start. No
// controle de PlayStation ela fica desligada, porque ali os mesmos botões pedem a confirmação.
func comboSair(pad string) string {
	if pad == "ps" {
		return "0"
	}
	return "4"
}

// gatilhosDS faz o R2 do controle de PS5 valer como o R do DS, junto com o R1, e passa o toque
// na tela pelo analógico (antes no R2) para o L2. Os eixos são os do perfil do RetroArch: L2 é
// o 3 e R2 é o 4; o eixo 15 não existe e desliga a função antiga do L2.
func gatilhosDS() []string {
	return []string{`input_player1_r_axis = "+4"`, `input_player1_r2_axis = "+3"`, `input_player1_l2_axis = "+15"`}
}

// configPCSX2 deixa o PS2 pronto na primeira instalação, com teclado e controle no jogador 1.
// Em uma configuração que já exista, só atualiza as teclas antigas do próprio Fliperama.
func (a *App) configPCSX2(dir string) error {
	ini := filepath.Join(dir, "inis", "PCSX2.ini")
	if b, err := os.ReadFile(ini); err == nil {
		return trocarTeclasPCSX2(ini, string(b))
	}
	os.MkdirAll(filepath.Dir(ini), 0o755)
	var b strings.Builder
	b.WriteString("[UI]\nSettingsVersion = 1\nSetupWizardIncomplete = false\nConfirmShutdown = false\n\n")
	fmt.Fprintf(&b, "[Folders]\nBios = %s\n\n", filepath.Join(a.base, "bios"))
	b.WriteString("[EmuCore]\nEnableFastBoot = true\n\n[InputSources]\nKeyboard = true\nMouse = true\nSDL = true\nDInput = false\nXInput = false\nSDLControllerEnhancedMode = true\n\n[Pad1]\nType = DualShock2\n")
	for _, x := range [][3]string{
		{"Up", "Up", "DPadUp"}, {"Right", "Right", "DPadRight"}, {"Down", "Down", "DPadDown"}, {"Left", "Left", "DPadLeft"},
		{"Triangle", "S", "FaceNorth"}, {"Circle", "C", "FaceEast"}, {"Cross", "X", "FaceSouth"}, {"Square", "Z", "FaceWest"},
		{"Select", "Backspace", "Back"}, {"Start", "Return", "Start"}, {"L1", "Q", "LeftShoulder"}, {"R1", "W", "RightShoulder"},
		{"L2", "E", "+LeftTrigger"}, {"R2", "R", "+RightTrigger"}, {"L3", "V", "LeftStick"}, {"R3", "B", "RightStick"},
		{"LUp", "I", "-LeftY"}, {"LRight", "L", "+LeftX"}, {"LDown", "K", "+LeftY"}, {"LLeft", "J", "-LeftX"},
		{"RUp", "T", "-RightY"}, {"RRight", "H", "+RightX"}, {"RDown", "G", "+RightY"}, {"RLeft", "F", "-RightX"}} {
		fmt.Fprintf(&b, "%s = Keyboard/%s\n%s = SDL-0/%s\n", x[0], x[1], x[0], x[2])
	}
	b.WriteString("LargeMotor = SDL-0/LargeMotor\nSmallMotor = SDL-0/SmallMotor\n\n[Hotkeys]\nOpenPauseMenu = Keyboard/Escape\nOpenPauseMenu = SDL-0/LeftStick & SDL-0/RightStick\n" +
		"ShutdownVM = SDL-0/Back & SDL-0/Start\nSaveStateToSlot = Keyboard/F2\nLoadStateFromSlot = Keyboard/F4\nToggleTurbo = Keyboard/Space\nScreenshot = Keyboard/F8\nToggleFullscreen = Keyboard/Alt & Keyboard/Return\n")
	return os.WriteFile(ini, []byte(b.String()), 0o644)
}

// trocarTeclasPCSX2 leva as teclas da primeira versão do Fliperama para as atuais. Se o
// usuário mudou qualquer uma delas, não mexe em nada.
func trocarTeclasPCSX2(ini, txt string) error {
	r := [][3]string{{"Circle", "X", "C"}, {"Cross", "Z", "X"}, {"Square", "A", "Z"}, {"L3", "C", "V"}, {"R3", "V", "B"}}
	for _, x := range r {
		if !strings.Contains(txt, "\n"+x[0]+" = Keyboard/"+x[1]+"\n") {
			return nil
		}
	}
	for _, x := range r {
		txt = strings.Replace(txt, "\n"+x[0]+" = Keyboard/"+x[1]+"\n", "\n"+x[0]+" = Keyboard/"+x[2]+"\n", 1)
	}
	return os.WriteFile(ini, []byte(txt), 0o644)
}
