package main

import "testing"

func TestEscolherCapa(t *testing.T) {
	for _, c := range [][3]string{
		{"n64", "Legend of Zelda, The - Ocarina of Time (U) (V1.2) [!]", "Legend of Zelda, The - Ocarina of Time (USA)"},
		{"n64", "Zelda Ocarina of Time", "Legend of Zelda, The - Ocarina of Time (USA)"},
		{"nds", "Pokemon - HeartGold Version (USA)", "Pokemon - HeartGold Version (USA)"},
		{"ps1", "Disney's Hercules Action Game (USA) (Rerelease)", "Disney's Hercules Action Game (USA) (Rerelease)"},
		{"ps1", "Metal Slug X (USA)", "Metal Slug X (USA)"},
		{"ps2", "Metal Slug Anthology (USA)", "Metal Slug Anthology (USA)"},
		{"gb", "Pokemon Red", "Pokemon - Red Version (USA, Europe)"},
		{"gba", "Pokemon Emerald", "Pokemon - Emerald Version (USA, Europe)"},
		{"snes", "Super Mario World (U) [!]", "Super Mario World (USA)"},
		{"nes", "Mega Man 2 (E)", "Mega Man 2 (Europe)"},
		{"nes", "Jogo que nao existe 99", ""},
	} {
		r, ok := escolherCapa(c[1], indiceCapas(c[0]))
		if ok != (c[2] != "") || r.nome != c[2] {
			t.Errorf("%s: %q, esperava %q", c[1], r.nome, c[2])
		}
	}
	for _, s := range []string{"ps1", "ps2", "ps3", "psp", "vita", "nes", "snes", "n64", "gc", "wii", "wiiu", "gb", "gbc", "gba", "nds", "3ds", "md", "sms", "saturn", "xbox", "pce", "ws"} {
		if i := indiceCapas(s); len(i) < 50 || i[0].repo == "" {
			t.Errorf("índice de %s: %d", s, len(i))
		}
	}
}
