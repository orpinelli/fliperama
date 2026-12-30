package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Teclado e controle ficam ligados ao mesmo tempo no jogador 1: vale o que o usuário tocar.
// O controle de PS5 é configurado pelos perfis do próprio RetroArch.

// atalhos do RetroArch que usam letras e atrapalhariam o jogo no teclado
var atalhosOff = strings.Fields(`close_content reset hold_fast_forward toggle_slowmotion hold_slowmotion rewind pause_toggle frame_advance
 state_slot_increase state_slot_decrease play_replay record_replay halt_replay save_replay_checkpoint prev_replay_checkpoint
 next_replay_checkpoint replay_slot_increase replay_slot_decrease disk_eject_toggle disk_next disk_prev shader_toggle shader_hold shader_next shader_prev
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
	Dir    string  `json:"dir"` // teclas do direcional
	Esq    string  `json:"esq"` // do analógico esquerdo
	Dire   string  `json:"dire"`
}

var teclasDirecao = map[string][]string{ // cima, baixo, esquerda, direita
	"setas": {"up", "down", "left", "right"},
	"ijkl":  {"i", "k", "j", "l"},
	"tfgh":  {"t", "g", "f", "h"},
}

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
	so := func(t string) Controle { return Controle{Teclas: teclas(t), Dir: "setas"} }
	// nestes, o analógico é o principal e fica nas setas
	analogico := func(t string) Controle {
		return Controle{Teclas: teclas(t), Dir: "tfgh", Esq: "setas", Dire: "ijkl"}
	}
	switch sis {
	case "ps1", "ps2", "psp", "vita":
		return Controle{Teclas: teclas(botoesPS), Dir: "setas", Esq: "ijkl", Dire: "tfgh"}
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

func teclasRetroarch(sis string) []string {
	var l []string
	for _, n := range atalhosOff {
		l = append(l, fmt.Sprintf(`input_%s = "nul"`, n))
	}
	l = append(l, `input_exit_emulator = "escape"`, `input_menu_toggle = "f1"`, `input_save_state = "f2"`, `input_load_state = "nul"`, `input_screenshot = "f4"`,
		`input_toggle_fast_forward = "space"`, `input_audio_mute = "f9"`, `input_volume_down = "f10"`, `input_volume_up = "f11"`)
	c := controle(sis)
	p := func(n, t string) { l = append(l, fmt.Sprintf(`input_player1_%s = "%s"`, n, t)) }
	usa := map[string]string{}
	for _, t := range c.Teclas {
		usa[t.Bot] = t.Tecla
	}
	for _, b := range []string{"a", "b", "x", "y", "l", "r", "l2", "r2", "l3", "r3", "start", "select", "turbo"} {
		if usa[b] == "" {
			usa[b] = "nul"
		}
		p(b, usa[b])
	}
	direcao := func(ts string, nomes ...string) {
		for i, n := range nomes {
			t := "nul"
			if d := teclasDirecao[ts]; d != nil {
				t = d[i]
			}
			p(n, t)
		}
	}
	direcao(c.Dir, "up", "down", "left", "right")
	direcao(c.Esq, "l_y_minus", "l_y_plus", "l_x_minus", "l_x_plus")
	direcao(c.Dire, "r_y_minus", "r_y_plus", "r_x_minus", "r_x_plus")
	return l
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
