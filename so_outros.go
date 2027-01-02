//go:build !windows

package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"time"
)

func esconderJanela(*exec.Cmd)  {}
func abrir(alvo string) error   { fmt.Println("abrir", alvo); return nil }
func aviso(t string)            { fmt.Println(t) }
func assumir(string) bool       { return true }
func jaAberto() bool            { return false }
func janela(a *App, url string) { fmt.Println(url); select {} }
func trazerFliperama(*App, int) { fmt.Println("trazer fliperama") }
func voltarAoFliperama()        {}

// nos testes, um arquivo lista os jogos que não estão na frente
func jogoNaFrente(pid int) bool {
	b, _ := os.ReadFile(os.Getenv("FLIPERAMA_ATRAS"))
	return !strings.Contains(" "+string(b)+" ", fmt.Sprintf(" %d ", pid))
}
func vigiarCamadas(*App, *partida) {}
func mostrarFliperama()            { fmt.Println("mostrar fliperama") }
func trazerJogo(*App, int)         { fmt.Println("trazer jogo") }

// fora do Windows só há testes: grava o cartão quando pedem e deixa o RetroArch mostrar o texto.
func mostrarAviso(c *image.RGBA, _ int, _ time.Duration) error {
	if arq := os.Getenv("FLIPERAMA_AVISO"); arq != "" {
		if f, err := os.Create(arq); err == nil {
			png.Encode(f, c)
			f.Close()
		}
	}
	return errors.New("só no Windows")
}

var atualizarTela = func() {}

func mostrarVolume(c *image.RGBA, pid int, t time.Duration) error { return mostrarAviso(c, pid, t) }
