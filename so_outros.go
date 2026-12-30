//go:build !windows

package main

import (
	"fmt"
	"os/exec"
)

func esconderJanela(*exec.Cmd)  {}
func abrir(alvo string) error   { fmt.Println("abrir", alvo); return nil }
func aviso(t string)            { fmt.Println(t) }
func assumir(string) bool       { return true }
func jaAberto() bool            { return false }
func janela(a *App, url string) { fmt.Println(url); select {} }
func trazerFliperama()          { fmt.Println("trazer fliperama") }
func trazerJogo(pid int)        { fmt.Println("trazer jogo") }
