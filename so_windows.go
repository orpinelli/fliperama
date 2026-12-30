package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

func esconderJanela(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func abrir(alvo string) error {
	verbo, _ := windows.UTF16PtrFromString("open")
	p, err := windows.UTF16PtrFromString(alvo)
	if err != nil {
		return err
	}
	var dir *uint16
	if filepath.Ext(alvo) == ".exe" {
		dir, _ = windows.UTF16PtrFromString(filepath.Dir(alvo))
	}
	return windows.ShellExecute(0, verbo, p, nil, dir, windows.SW_SHOWNORMAL)
}

func aviso(t string) {
	m, _ := windows.UTF16PtrFromString(t)
	c, _ := windows.UTF16PtrFromString("Fliperama")
	windows.MessageBox(0, m, c, windows.MB_OK|windows.MB_ICONWARNING)
}

func jaAberto() bool {
	n, _ := windows.UTF16PtrFromString("Local\\FliperamaPessoal")
	_, err := windows.CreateMutex(nil, false, n)
	return err == windows.ERROR_ALREADY_EXISTS
}

// assumir trata um Fliperama já aberto: se for a mesma versão, traz a janela para a
// frente; se for antiga, fecha-a e deixa esta continuar.
func assumir(base string) bool {
	u := windows.NewLazySystemDLL("user32.dll")
	classe, _ := windows.UTF16PtrFromString("webview")
	titulo, _ := windows.UTF16PtrFromString("Fliperama")
	achar := func() uintptr {
		h, _, _ := u.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(classe)), uintptr(unsafe.Pointer(titulo)))
		return h
	}
	h := achar()
	v, _ := os.ReadFile(filepath.Join(base, arqVersao))
	if h != 0 && string(v) == versao {
		u.NewProc("ShowWindow").Call(h, 9)
		u.NewProc("SetForegroundWindow").Call(h)
		return false
	}
	if h != 0 {
		u.NewProc("PostMessageW").Call(h, 0x0010, 0, 0) // WM_CLOSE
	}
	for i := 0; i < 50; i++ {
		if achar() == 0 {
			time.Sleep(700 * time.Millisecond)
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	aviso("Feche a janela antiga do Fliperama e abra de novo.")
	return false
}

func janela(a *App, url string) {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(os.Getenv("LOCALAPPDATA"), "Fliperama"),
		WindowOptions: webview2.WindowOptions{Title: "Fliperama", Width: 1280, Height: 800, Center: true},
	})
	if w == nil { // sem WebView2: usa o Edge em modo aplicativo
		a.log("WebView2 indisponível; abrindo no Edge")
		for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			edge := filepath.Join(os.Getenv(v), "Microsoft", "Edge", "Application", "msedge.exe")
			if _, err := os.Stat(edge); err == nil {
				exec.Command(edge, "--app="+url, "--user-data-dir="+filepath.Join(os.Getenv("LOCALAPPDATA"), "Fliperama", "edge")).Run()
				return
			}
		}
		abrir(url)
		aviso("O Fliperama abriu no seu navegador. Feche esta mensagem para encerrar.")
		return
	}
	a.log("janela aberta")
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
}
