package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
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

// atalhoIniciar põe o Fliperama no Menu Iniciar: a pesquisa do Windows só encontra, e só guarda
// em "Recentes", os programas que têm um atalho lá. Se o usuário apagar o atalho, ele não volta.
func atalhoIniciar(a *App) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	a.mu.Lock()
	feito := a.dados.Atalho == exe
	a.mu.Unlock()
	if feito {
		return
	}
	lnk := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Fliperama.lnk")
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference='Stop'; $s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:FLI_LNK); $s.TargetPath=$env:FLI_EXE; $s.WorkingDirectory=$env:FLI_DIR; $s.Description='Meus jogos'; $s.Save()")
	c.Env = append(os.Environ(), "FLI_LNK="+lnk, "FLI_EXE="+exe, "FLI_DIR="+filepath.Dir(exe))
	esconderJanela(c)
	if b, err := c.CombinedOutput(); err != nil {
		a.log("atalho do Menu Iniciar: %v %.200s", err, b)
		return
	}
	a.log("atalho criado no Menu Iniciar")
	a.mu.Lock()
	a.dados.Atalho = exe
	a.salvar()
	a.mu.Unlock()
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
	aviso("O Fliperama anterior ainda está aberto. Se houver um jogo em uso, saia dele, feche a janela do Fliperama e abra de novo.")
	return false
}

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	hwndFliperama uintptr
)

func chamar(nome string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(nome).Call(args...)
	return r
}

const (
	swpSoOrdem   = 0x0001 | 0x0002 | 0x4000 // não move nem redimensiona, e não espera a outra janela
	swpMostrar   = 0x0040
	swpNaoAtivar = 0x0010
	swRestaurar  = 9
	swMinimizar  = 6
)

// ativar pede o primeiro plano sem nunca esperar pela janela atual: o jogo pode estar ocupado
// e uma chamada que espera travaria os dois programas.
func ativar(h uintptr) bool {
	if chamar("IsIconic", h) != 0 {
		chamar("ShowWindowAsync", h, swRestaurar)
	}
	for i := 0; i < 8; i++ {
		if chamar("GetForegroundWindow") == h {
			return true
		}
		// o Windows só aceita a troca vinda de quem recebeu a última tecla
		chamar("keybd_event", 0x12, 0, 0, 0)
		chamar("SetForegroundWindow", h)
		chamar("keybd_event", 0x12, 0, 2, 0)
		time.Sleep(50 * time.Millisecond)
	}
	return chamar("GetForegroundWindow") == h
}

// trazerFliperama põe a janela por cima do jogo para mostrar a lista de saves.
func trazerFliperama(a *App, pid int) {
	h := hwndFliperama
	if h == 0 {
		a.log("saves: sem janela para mostrar")
		return
	}
	virarSelecao(a, h, janelaDoJogo(pid))
	chamar("SetWindowPos", h, ^uintptr(0), 0, 0, 0, 0, swpSoOrdem|swpMostrar)
	ok := ativar(h)
	if !ok { // o jogo não soltou a tela: minimiza-o
		if j := janelaDoJogo(pid); j != 0 {
			chamar("ShowWindowAsync", j, swMinimizar)
			time.Sleep(200 * time.Millisecond)
			ok = ativar(h)
		}
		a.log("saves: jogo minimizado, em primeiro plano: %v", ok)
		return
	}
	a.log("saves: lista em primeiro plano")
}

var (
	normalMu sync.Mutex
	normal   struct { // como a janela era antes de virar seletor
		guardada bool
		estilo   uintptr
		lugar    retangulo
	}
)

const (
	gwlEstilo  = ^uintptr(15) // -16
	swpMoldura = 0x0020
	swpSemZ    = 0x0004
	swpNaoEspe = 0x4000
)

// virarSelecao tira a moldura da janela e a põe junto do botão "Meus saves", sobre o jogo.
func virarSelecao(a *App, h, jogo uintptr) {
	a.mu.Lock()
	var s selecao
	if a.partida != nil {
		s = a.partida.sel
	}
	a.mu.Unlock()
	var t retangulo
	if s.L < 1 || s.A < 1 || s.Base < 1 || jogo == 0 {
		return
	}
	if r, _, _ := user32.NewProc("GetWindowRect").Call(jogo, uintptr(unsafe.Pointer(&t))); r == 0 || t.Dir-t.Esq < 300 {
		return
	}
	normalMu.Lock()
	defer normalMu.Unlock()
	if !normal.guardada {
		if chamar("IsIconic", h) != 0 {
			chamar("ShowWindow", h, 4) // restaura sem ativar
		}
		normal.estilo = chamar("GetWindowLongPtrW", h, gwlEstilo)
		user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&normal.lugar)))
		normal.guardada = true
	}
	x, y, l, al := s.lugar(int(t.Dir-t.Esq), int(t.Base-t.Topo))
	chamar("SetWindowLongPtrW", h, gwlEstilo, 0x80000000|0x02000000|normal.estilo&0x10000000) // só o miolo
	chamar("SetWindowPos", h, ^uintptr(0), uintptr(int(t.Esq)+x), uintptr(int(t.Topo)+y), uintptr(l), uintptr(al), swpMoldura|swpNaoAtivar|swpMostrar)
}

// voltarJanela desfaz virarSelecao.
func voltarJanela() {
	normalMu.Lock()
	defer normalMu.Unlock()
	if !normal.guardada {
		return
	}
	normal.guardada = false
	h, r := hwndFliperama, normal.lugar
	chamar("SetWindowLongPtrW", h, gwlEstilo, normal.estilo)
	chamar("SetWindowPos", h, 0, uintptr(r.Esq), uintptr(r.Topo), uintptr(r.Dir-r.Esq), uintptr(r.Base-r.Topo), swpMoldura|swpNaoAtivar|swpSemZ|swpNaoEspe)
}

// jogoNaFrente diz se a janela em uso é a do jogo.
func jogoNaFrente(pid int) bool {
	h := chamar("GetForegroundWindow")
	var dono uint32
	user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&dono)))
	return h != 0 && int(dono) == pid
}

// mostrarFliperama deixa a janela no tamanho normal, à frente do jogo, para escolher outro.
func mostrarFliperama() {
	if hwndFliperama == 0 {
		return
	}
	voltarJanela()
	chamar("SetWindowPos", hwndFliperama, ^uintptr(1), 0, 0, 0, 0, swpSoOrdem|swpNaoAtivar)
	ativar(hwndFliperama)
}

// trazerJogo devolve a tela ao emulador. A janela do Fliperama vai para trás da do jogo: só deixar de
// ficar por cima de todas a manteria na frente quando o jogo já é a janela em uso, como depois de um
// clique nele.
func trazerJogo(a *App, pid int) {
	j := janelaDoJogo(pid)
	atras := func() {
		if hwndFliperama != 0 && j != 0 {
			chamar("SetWindowPos", hwndFliperama, j, 0, 0, 0, 0, swpSoOrdem|swpNaoAtivar)
		}
	}
	if hwndFliperama != 0 {
		chamar("SetWindowPos", hwndFliperama, ^uintptr(1), 0, 0, 0, 0, swpSoOrdem|swpNaoAtivar)
	}
	atras()
	if j != 0 {
		ok := ativar(j)
		chamar("SetWindowPos", j, 0, 0, 0, 0, 0, swpSoOrdem|swpNaoAtivar)
		a.log("de volta ao jogo: %v", ok)
	}
	voltarJanela()
	atras()
}

var (
	jogoMu    sync.Mutex
	jogoPid   uint32
	jogoHwnd  uintptr
	acharJogo = windows.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid != jogoPid || chamar("IsWindowVisible", h) == 0 || chamar("GetWindow", h, 4) != 0 {
			return 1
		}
		jogoHwnd = h
		return 0
	})
)

func janelaDoJogo(pid int) uintptr {
	jogoMu.Lock()
	defer jogoMu.Unlock()
	jogoPid, jogoHwnd = uint32(pid), 0
	chamar("EnumWindows", acharJogo, 0)
	return jogoHwnd
}

// voltarAoFliperama mostra a janela quando o jogo termina.
func voltarAoFliperama() {
	if hwndFliperama == 0 {
		return
	}
	atualizarTela()
	voltarJanela()
	chamar("SetWindowPos", hwndFliperama, ^uintptr(1), 0, 0, 0, 0, swpSoOrdem|swpNaoAtivar)
	ativar(hwndFliperama)
}

var (
	procOriginal uintptr
	podeFechar   func() bool
	procFechar   = windows.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		if msg == 0x0010 && !podeFechar() { // WM_CLOSE
			return 0
		}
		return chamar("CallWindowProcW", procOriginal, h, msg, wp, lp)
	})
)

// vigiarFechar passa a consultar f antes de a janela fechar. Chamada na linha da própria janela.
func vigiarFechar(h uintptr, f func() bool) {
	podeFechar = f
	const gwlpWndProc = ^uintptr(3) // -4
	procOriginal = chamar("SetWindowLongPtrW", h, gwlpWndProc, procFechar)
}

// atualizarTela faz a tela conferir a situação na hora, mesmo coberta pelo jogo.
var atualizarTela = func() {}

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
	go atalhoIniciar(a)
	defer w.Destroy()
	hwndFliperama = uintptr(w.Window())
	vigiarFechar(hwndFliperama, a.fecharJanela)
	atualizarTela = func() { w.Dispatch(func() { w.Eval("sondar()") }) }
	w.Navigate(url)
	w.Run()
}
