package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"time"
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
	if a.dados.Nucleo.Versao != versao {
		a.dados.Nucleo = situacaoNucleo{Versao: versao}
	}
	if a.falhasSeguidas >= 2 || !a.dados.Nucleo.Bom && a.dados.Nucleo.Falhas >= 2 {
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

// situacaoNucleo guarda se o núcleo próprio funciona neste computador.
type situacaoNucleo struct {
	Versao string `json:"versao,omitempty"`
	Bom    bool   `json:"bom,omitempty"`    // já rodou um jogo por mais de um minuto
	Falhas int    `json:"falhas,omitempty"` // seguidas, antes de rodar bem
}

// conferirNucleo registra como foi a partida e diz se convém abrir o jogo de novo. Uma falha
// isolada não condena o núcleo: só depois de duas seguidas o jogo abre com o oficial, e quem já
// rodou bem ganha nova chance na próxima vez. Pede a.mu travado.
func (a *App) conferirNucleo(falhou bool, durou time.Duration) bool {
	n := &a.dados.Nucleo
	if falhou && durou < 12*time.Second {
		a.falhasSeguidas++
		n.Falhas++
		return true
	}
	a.falhasSeguidas = 0
	if durou > time.Minute {
		n.Bom, n.Falhas = true, 0
	}
	return false
}
