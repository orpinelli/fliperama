package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

// nucleoDS prepara o núcleo de DS que mantém o som em velocidade normal ao acelerar o jogo.
// Ele fica em uma pasta à parte; se algo der errado, vale o oficial. Pede a.mu travado.
func (a *App) nucleoDS(dir, oficial string) string {
	a.usandoNucleo = ""
	gz, err := arquivos.ReadFile("nucleos/melondsds.gz")
	if err != nil {
		return oficial
	}
	soma := sha256.Sum256(gz)
	versao := hex.EncodeToString(soma[:6])
	if a.dados.NucleoRuim == versao {
		return oficial
	}
	pasta := filepath.Join(dir, "cores", "fliperama")
	arq, marca := filepath.Join(pasta, "melondsds_libretro.dll"), filepath.Join(pasta, "versao.txt")
	if v, _ := os.ReadFile(marca); string(v) != versao || !existe(arq) {
		z, err := gzip.NewReader(bytes.NewReader(gz))
		var b []byte
		if err == nil {
			b, err = io.ReadAll(z)
		}
		if err == nil {
			err = os.MkdirAll(pasta, 0o755)
		}
		if err == nil {
			err = os.WriteFile(arq, b, 0o755)
		}
		if err == nil {
			err = os.WriteFile(marca, []byte(versao), 0o644)
		}
		if err != nil {
			a.log("núcleo de DS: %v", err)
			return oficial
		}
	}
	a.usandoNucleo = versao
	return arq
}

func existe(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
