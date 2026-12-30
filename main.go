// Fliperama: biblioteca pessoal de jogos que abre cada um no emulador certo.
package main

import (
	"os"
	"path/filepath"
	"runtime"
)

// versao muda a cada compilação (-ldflags "-X main.versao=...").
var versao = "dev"

const arqVersao = "emuladores/.versao"

func main() {
	runtime.LockOSThread()
	base := os.Getenv("FLIPERAMA_BASE")
	if base == "" {
		exe, err := os.Executable()
		if err != nil {
			aviso(err.Error())
			return
		}
		base = filepath.Dir(exe)
	}
	if jaAberto() && !assumir(base) {
		return
	}
	a, err := novoApp(base)
	if err != nil {
		aviso("Não foi possível iniciar: " + err.Error())
		return
	}
	os.WriteFile(filepath.Join(base, arqVersao), []byte(versao), 0o644)
	url, err := a.servir()
	if err != nil {
		aviso("Não foi possível iniciar: " + err.Error())
		return
	}
	janela(a, url)
}
