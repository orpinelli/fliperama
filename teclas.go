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
var atalhosOff = strings.Fields(`close_content reset hold_fast_forward toggle_slowmotion hold_slowmotion rewind pause_toggle frame_advance audio_mute
 volume_up volume_down state_slot_increase state_slot_decrease play_replay record_replay halt_replay save_replay_checkpoint prev_replay_checkpoint
 next_replay_checkpoint replay_slot_increase replay_slot_decrease disk_eject_toggle disk_next disk_prev shader_toggle shader_hold shader_next shader_prev
 cheat_toggle cheat_index_plus cheat_index_minus recording_toggle streaming_toggle turbo_fire_toggle grab_mouse_toggle game_focus_toggle toggle_fullscreen
 desktop_menu_toggle swap_screens screen_layout_next toggle_vrr_runloop runahead_toggle preempt_toggle video_filter_toggle fps_toggle toggle_statistics ai_service
 netplay_ping_toggle netplay_host_toggle netplay_game_watch netplay_player_chat netplay_fade_chat_toggle overlay_next osk_toggle`)

func teclasRetroarch(sis string) []string {
	var l []string
	for _, n := range atalhosOff {
		l = append(l, fmt.Sprintf(`input_%s = "nul"`, n))
	}
	l = append(l, `input_exit_emulator = "escape"`, `input_menu_toggle = "f1"`, `input_save_state = "f2"`, `input_load_state = "f4"`,
		`input_toggle_fast_forward = "space"`, `input_screenshot = "f8"`)
	setas := []string{"up", "down", "left", "right"}
	ijkl := []string{"i", "k", "j", "l"}
	tfgh := []string{"t", "g", "f", "h"}
	dir, esq, dire := setas, ijkl, tfgh
	if sis == "n64" || sis == "gc" || sis == "wii" || sis == "wiiu" || sis == "3ds" || sis == "xbox" { // no N64 e no GameCube o analógico é o principal e os botões C ficam no direito
		dir, esq, dire = tfgh, setas, ijkl
	}
	p := func(n, t string) { l = append(l, fmt.Sprintf(`input_player1_%s = "%s"`, n, t)) }
	for i, n := range []string{"up", "down", "left", "right"} {
		p(n, dir[i])
	}
	for i, n := range []string{"y_minus", "y_plus", "x_minus", "x_plus"} {
		p("l_"+n, esq[i])
		p("r_"+n, dire[i])
	}
	for _, x := range [][2]string{{"b", "z"}, {"a", "x"}, {"y", "a"}, {"x", "s"}, {"l", "q"}, {"r", "w"}, {"l2", "e"}, {"r2", "r"},
		{"l3", "c"}, {"r3", "v"}, {"start", "enter"}, {"select", "backspace"}, {"turbo", "nul"}} {
		p(x[0], x[1])
	}
	return l
}

// configPCSX2 deixa o PS2 pronto na primeira instalação, com teclado e controle no jogador 1.
// Nunca mexe em uma configuração que já exista.
func (a *App) configPCSX2(dir string) error {
	ini := filepath.Join(dir, "inis", "PCSX2.ini")
	if _, err := os.Stat(ini); err == nil {
		return nil
	}
	os.MkdirAll(filepath.Dir(ini), 0o755)
	var b strings.Builder
	b.WriteString("[UI]\nSettingsVersion = 1\nSetupWizardIncomplete = false\nConfirmShutdown = false\n\n")
	fmt.Fprintf(&b, "[Folders]\nBios = %s\n\n", filepath.Join(a.base, "bios"))
	b.WriteString("[EmuCore]\nEnableFastBoot = true\n\n[InputSources]\nKeyboard = true\nMouse = true\nSDL = true\nDInput = false\nXInput = false\nSDLControllerEnhancedMode = true\n\n[Pad1]\nType = DualShock2\n")
	for _, x := range [][3]string{
		{"Up", "Up", "DPadUp"}, {"Right", "Right", "DPadRight"}, {"Down", "Down", "DPadDown"}, {"Left", "Left", "DPadLeft"},
		{"Triangle", "S", "FaceNorth"}, {"Circle", "X", "FaceEast"}, {"Cross", "Z", "FaceSouth"}, {"Square", "A", "FaceWest"},
		{"Select", "Backspace", "Back"}, {"Start", "Return", "Start"}, {"L1", "Q", "LeftShoulder"}, {"R1", "W", "RightShoulder"},
		{"L2", "E", "+LeftTrigger"}, {"R2", "R", "+RightTrigger"}, {"L3", "C", "LeftStick"}, {"R3", "V", "RightStick"},
		{"LUp", "I", "-LeftY"}, {"LRight", "L", "+LeftX"}, {"LDown", "K", "+LeftY"}, {"LLeft", "J", "-LeftX"},
		{"RUp", "T", "-RightY"}, {"RRight", "H", "+RightX"}, {"RDown", "G", "+RightY"}, {"RLeft", "F", "-RightX"}} {
		fmt.Fprintf(&b, "%s = Keyboard/%s\n%s = SDL-0/%s\n", x[0], x[1], x[0], x[2])
	}
	b.WriteString("LargeMotor = SDL-0/LargeMotor\nSmallMotor = SDL-0/SmallMotor\n\n[Hotkeys]\nOpenPauseMenu = Keyboard/Escape\nOpenPauseMenu = SDL-0/LeftStick & SDL-0/RightStick\n" +
		"ShutdownVM = SDL-0/Back & SDL-0/Start\nSaveStateToSlot = Keyboard/F2\nLoadStateFromSlot = Keyboard/F4\nToggleTurbo = Keyboard/Space\nScreenshot = Keyboard/F8\nToggleFullscreen = Keyboard/Alt & Keyboard/Return\n")
	return os.WriteFile(ini, []byte(b.String()), 0o644)
}
