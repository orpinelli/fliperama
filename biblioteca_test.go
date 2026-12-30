package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNome(t *testing.T) {
	for a, b := range map[string]string{
		"Harvest Moon BTN PTBR": "Harvest Moon BTN PTBR", "Legend of Zelda, The (USA) [!]": "The Legend of Zelda",
		"Chrono_Trigger (U)": "Chrono Trigger", "(teste)": "(teste)", "Addams Family, The - Pugsley (USA)": "The Addams Family - Pugsley"} {
		if g := nomeBonito(a); g != b {
			t.Errorf("%q: %q, esperado %q", a, g, b)
		}
	}
}

func grava(t *testing.T, p, s string) {
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVarrer(t *testing.T) {
	d := t.TempDir()
	grava(t, d+"/ps1/A.cue", "FILE \"A.bin\" BINARY\r\n  TRACK 01 MODE2/2352\r\n")
	grava(t, d+"/ps1/A.bin", "x")
	grava(t, d+"/ps1/B.bin", "x")
	grava(t, d+"/ps1/multi/C.m3u", "C1.chd\nC2.chd\n")
	grava(t, d+"/ps1/multi/C1.chd", "x")
	grava(t, d+"/ps1/multi/C2.chd", "x")
	grava(t, d+"/ps1/leia.txt", "x")
	js := varrer(d, Sistema{ID: "ps1", Ext: []string{"cue", "chd", "m3u", "bin"}})
	if len(js) != 3 || js[0].ID != "ps1/A.cue" || js[1].ID != "ps1/B.bin" || js[2].ID != "ps1/multi/C.m3u" {
		t.Fatalf("%+v", js)
	}
	grava(t, d+"/ps3/Meu Jogo/PS3_GAME/USRDIR/EBOOT.BIN", "x")
	js = varrer(d, Sistema{ID: "ps3", Ext: []string{"iso"}})
	if len(js) != 1 || js[0].Nome != "Meu Jogo" {
		t.Fatalf("%+v", js)
	}
}
