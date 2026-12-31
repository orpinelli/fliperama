package main

import (
	"image"
	"image/color"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// janelaTeste cria uma janela comum e atende as mensagens dela, com pausas de "ocupado".
func janelaTeste(titulo string, l, a int, ocupado time.Duration, pronta chan<- uintptr) {
	runtime.LockOSThread()
	n, _ := windows.UTF16PtrFromString("Teste" + titulo)
	c := classeJanela{Nome: n, Proc: user32.NewProc("DefWindowProcW").Addr(), Fundo: 6}
	c.Tam = uint32(unsafe.Sizeof(c))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
	h, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(n)), 0x90000000, 0, 0, uintptr(l), uintptr(a), 0, 0, 0, 0)
	chamar("SetForegroundWindow", h)
	if pronta != nil {
		pronta <- h
	}
	for {
		var m mensagem
		for r, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r != 0; r, _, _ = user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) {
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
		time.Sleep(10*time.Millisecond + ocupado)
	}
}

func TestMain(m *testing.M) {
	if v := os.Getenv("FLIPERAMA_JOGO_TESTE"); v != "" { // processo que faz o papel do emulador
		d, _ := time.ParseDuration(v)
		janelaTeste("Jogo", int(chamar("GetSystemMetrics", 0)), int(chamar("GetSystemMetrics", 1)), d, nil)
	}
	os.Exit(m.Run())
}

func TestListaPorCimaDoJogo(t *testing.T) {
	pronta := make(chan uintptr)
	go janelaTeste("Fliperama", 900, 600, 0, pronta)
	hwndFliperama = <-pronta
	defer func() { hwndFliperama = 0 }()
	a := &App{}
	for _, ocupado := range []string{"0s", "3s"} { // com o jogo respondendo e com ele ocupado
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "FLIPERAMA_JOGO_TESTE="+ocupado)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		pid := c.Process.Pid
		var jogo uintptr
		for i := 0; i < 100 && jogo == 0; i++ {
			time.Sleep(50 * time.Millisecond)
			jogo = janelaDoJogo(pid)
		}
		if jogo == 0 {
			t.Fatal("o jogo de teste não abriu")
		}
		time.Sleep(500 * time.Millisecond)

		img := image.NewRGBA(image.Rect(0, 0, 400, 120))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		img.Set(0, 0, color.White)
		antes := chamar("GetForegroundWindow")
		if err := mostrarAviso(img, pid, 700*time.Millisecond); err != nil {
			t.Errorf("aviso: %v", err)
		}
		if chamar("GetForegroundWindow") != antes {
			t.Error("o aviso tirou o foco do jogo")
		}

		rapido := func(nome string, f func()) {
			fim := make(chan bool)
			go func() { f(); close(fim) }()
			select {
			case <-fim:
			case <-time.After(5 * time.Second):
				t.Fatalf("%s travou (jogo ocupado: %s)", nome, ocupado)
			}
		}
		if !jogoNaFrente(pid) {
			t.Error("o jogo está na frente e não foi percebido")
		}
		a.partida = &partida{sel: selecao{Topo: 1, Base: 40, L: 420, A: 290, centro: true}}
		rapido("abrir a lista", func() { trazerFliperama(a, pid) })
		if f := chamar("GetForegroundWindow"); f != hwndFliperama {
			t.Errorf("a lista não ficou na frente (jogo ocupado: %s): %x, esperado %x", ocupado, f, hwndFliperama)
		}
		if jogoNaFrente(pid) {
			t.Error("o jogo continuaria andando atrás da pergunta")
		}
		var r retangulo
		medir := func() (int32, int32) {
			user32.NewProc("GetWindowRect").Call(hwndFliperama, uintptr(unsafe.Pointer(&r)))
			return r.Dir - r.Esq, r.Base - r.Topo
		}
		if l, al := medir(); l != 420 || al != 290 {
			t.Errorf("tamanho da pergunta: %dx%d", l, al)
		}
		if lt := int32(chamar("GetSystemMetrics", 0)); r.Esq != (lt-420)/2 {
			t.Errorf("a pergunta não ficou no meio: %+v", r)
		}
		rapido("escolher outro jogo", mostrarFliperama)
		time.Sleep(300 * time.Millisecond) // o Windows muda o tamanho sem esperar
		if l, al := medir(); l != 900 || al != 600 {
			t.Errorf("a janela inteira não apareceu: %dx%d", l, al)
		}
		if chamar("GetForegroundWindow") != hwndFliperama {
			t.Error("a janela inteira ficou atrás do jogo")
		}
		rapido("voltar ao jogo", func() { trazerJogo(a, pid) })
		if ocupado == "0s" && chamar("GetForegroundWindow") != jogo {
			t.Error("o jogo não voltou para a frente")
		}
		if ocupado == "0s" && !jogoNaFrente(pid) {
			t.Error("o jogo voltou e ficaria pausado")
		}
		c.Process.Kill()
		c.Wait()
	}
}

// Fechar a janela com um jogo aberto não pode encerrar o Fliperama.
func TestFecharJanela(t *testing.T) {
	pronta := make(chan uintptr)
	go janelaTeste("Fechar", 500, 400, 0, pronta)
	h := <-pronta
	deixar := make(chan bool, 1)
	vigiarFechar(h, func() bool { return <-deixar })
	for _, pode := range []bool{false, true} {
		deixar <- pode
		chamar("PostMessageW", h, 0x0010, 0, 0)
		time.Sleep(500 * time.Millisecond)
		if existe := chamar("IsWindow", h) != 0; existe == pode {
			t.Errorf("podia fechar: %v; continua aberta: %v", pode, existe)
		}
	}
}
