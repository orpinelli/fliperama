package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAtualizarSaves(t *testing.T) {
	a := &App{base: t.TempDir()}
	s := Sistema{ID: "nds"}
	dir := filepath.Join(a.base, "saves", "nds")
	est := filepath.Join(dir, "estados")
	os.MkdirAll(est, 0o755)
	os.MkdirAll(filepath.Join(dir, "atualizar"), 0o755)

	velho, novo := []byte("programa da versao 1"), []byte("programa da versao 2")
	mem := make([]byte, 300000)
	rand.New(rand.NewSource(1)).Read(mem)
	copy(mem[131060:], velho) // atravessa dois blocos
	cab := append([]byte("#RZIPv\x01#"), make([]byte, 12)...)
	binary.LittleEndian.PutUint32(cab[8:], 128<<10)
	binary.LittleEndian.PutUint64(cab[12:], uint64(len(mem)))
	save := fecharRZIP(cab, mem)

	arq := filepath.Join(est, "Jogo (Mod).state7")
	quando := time.Now().Add(-time.Hour).Truncate(time.Second)
	por := func(p string, b []byte) {
		t.Helper()
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, quando, quando)
	}
	por(arq, save)
	outro := filepath.Join(est, "Jogo.state7") // outro jogo: ninguém mexe
	por(outro, save)
	quebrado := filepath.Join(est, "Jogo (Mod).state8")
	por(quebrado, save[:len(save)-50])

	jogo := filepath.Join(a.base, "Jogo (Mod).nds")
	por(jogo, []byte("rom 1"))
	por(filepath.Join(dir, "atualizar", "Jogo (Mod).nds"), []byte("rom 2"))
	a.atualizarSaves(s, jogo) // sem regras, nada acontece
	if b, _ := os.ReadFile(arq); !bytes.Equal(b, save) {
		t.Fatal("mexeu no save de um jogo sem mod")
	}
	regras, _ := json.Marshal([]trecho{{hex.EncodeToString(novo), []string{hex.EncodeToString(velho)}}})
	os.WriteFile(filepath.Join(dir, "atualizar", "Jogo (Mod).json"), regras, 0o644)
	if b, _ := os.ReadFile(jogo); string(b) != "rom 1" {
		t.Fatal("trocou o jogo sem as regras dos saves")
	}
	for vez := 0; vez < 2; vez++ {
		a.atualizarSaves(s, jogo)
		if b, _ := os.ReadFile(jogo); string(b) != "rom 2" {
			t.Fatal("não trocou o jogo")
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "antes da atualizacao", "Jogo (Mod).nds")); string(b) != "rom 1" {
			t.Fatal("não guardou o jogo antigo")
		}
		b, _ := os.ReadFile(arq)
		m, err := abrirRZIP(b)
		if err != nil {
			t.Fatal(err)
		}
		certo := bytes.Clone(mem)
		copy(certo[131060:], novo)
		if !bytes.Equal(m, certo) {
			t.Fatal("o save não ficou com o programa novo")
		}
		if i, _ := os.Stat(arq); !i.ModTime().Equal(quando) {
			t.Fatal("a data do save mudou")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "antes da atualizacao", "Jogo (Mod).state7")); !bytes.Equal(b, save) {
		t.Fatal("não guardou o original")
	}
	if b, _ := os.ReadFile(outro); !bytes.Equal(b, save) {
		t.Fatal("mexeu no save de outro jogo")
	}
	if b, _ := os.ReadFile(quebrado); !bytes.Equal(b, save[:len(save)-50]) {
		t.Fatal("mexeu em um save quebrado")
	}
	its, _ := os.ReadDir(est)
	if len(its) != 3 {
		t.Fatal("sobrou arquivo temporário")
	}
}
