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

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	hwndFliperama uintptr
)

// paraFrente ativa uma janela mesmo quando outro programa está em uso.
func paraFrente(h uintptr) {
	atual, _, _ := user32.NewProc("GetForegroundWindow").Call()
	dela, _, _ := user32.NewProc("GetWindowThreadProcessId").Call(atual, 0)
	alvo, _, _ := user32.NewProc("GetWindowThreadProcessId").Call(h, 0)
	juntar := user32.NewProc("AttachThreadInput")
	if dela != 0 && alvo != 0 && dela != alvo {
		juntar.Call(dela, alvo, 1)
		defer juntar.Call(dela, alvo, 0)
	}
	user32.NewProc("BringWindowToTop").Call(h)
	user32.NewProc("SetForegroundWindow").Call(h)
}

const semMoverNemRedimensionar = 0x0001 | 0x0002

// trazerFliperama põe a janela por cima do jogo para mostrar a lista de saves.
func trazerFliperama() {
	h := hwndFliperama
	if h == 0 {
		return
	}
	if min, _, _ := user32.NewProc("IsIconic").Call(h); min != 0 {
		user32.NewProc("ShowWindow").Call(h, 9)
	}
	user32.NewProc("SetWindowPos").Call(h, ^uintptr(0), 0, 0, 0, 0, semMoverNemRedimensionar|0x0040) // sempre por cima
	paraFrente(h)
}

// trazerJogo devolve a tela ao emulador.
func trazerJogo(pid int) {
	if hwndFliperama != 0 {
		user32.NewProc("SetWindowPos").Call(hwndFliperama, ^uintptr(1), 0, 0, 0, 0, semMoverNemRedimensionar|0x0010)
	}
	jogoPid, jogoHwnd = uint32(pid), 0
	user32.NewProc("EnumWindows").Call(acharJogo, 0)
	if jogoHwnd != 0 {
		paraFrente(jogoHwnd)
	}
}

var (
	jogoPid   uint32
	jogoHwnd  uintptr
	acharJogo = windows.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		v, _, _ := user32.NewProc("IsWindowVisible").Call(h)
		if pid != jogoPid || v == 0 {
			return 1
		}
		var r struct{ e, t, d, b int32 }
		user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r)))
		if r.d-r.e < 300 {
			return 1
		}
		jogoHwnd = h
		return 0
	})
)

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
	hwndFliperama = uintptr(w.Window())
	w.Navigate(url)
	w.Run()
}
