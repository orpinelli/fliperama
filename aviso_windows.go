package main

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var gdi32 = windows.NewLazySystemDLL("gdi32.dll")

type retangulo struct{ Esq, Topo, Dir, Base int32 }

type classeJanela struct {
	Tam, Estilo                uint32
	Proc                       uintptr
	Extra1, Extra2             int32
	Inst, Icone, Cursor, Fundo uintptr
	Menu, Nome                 *uint16
	IconePeq                   uintptr
}

type mensagem struct {
	Hwnd    uintptr
	Msg     uint32
	W, L    uintptr
	Tempo   uint32
	X, Y    int32
	Privado uint32
}

var (
	avisoMu     sync.Mutex // um aviso por vez
	classeAviso = sync.OnceValue(func() *uint16 {
		n, _ := windows.UTF16PtrFromString("FliperamaAviso")
		c := classeJanela{Nome: n, Proc: user32.NewProc("DefWindowProcW").Addr()}
		c.Tam = uint32(unsafe.Sizeof(c))
		user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
		return n
	})
)

// mostrarAviso desenha a imagem em uma janela sempre por cima, que não recebe cliques nem foco,
// no canto inferior esquerdo da tela do jogo. Só volta depois que a janela apareceu.
func mostrarAviso(img *image.RGBA, pid int, tempo time.Duration) error {
	pronto := make(chan error, 1)
	go func() {
		avisoMu.Lock()
		defer avisoMu.Unlock()
		runtime.LockOSThread() // a janela pertence a esta linha de execução
		defer runtime.UnlockOSThread()
		h, err := janelaAviso(img, pid, false)
		pronto <- err
		if err != nil {
			return
		}
		defer chamar("DestroyWindow", h)
		for fim := time.Now().Add(tempo); time.Now().Before(fim); time.Sleep(15 * time.Millisecond) {
			var m mensagem
			for r, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r != 0; r, _, _ = user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) {
				user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
			}
		}
	}()
	select {
	case err := <-pronto:
		return err
	case <-time.After(6 * time.Second):
		return errors.New("a janela do aviso não respondeu")
	}
}

func janelaAviso(img *image.RGBA, pid int, centro bool) (uintptr, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	tela := retangulo{0, 0, int32(chamar("GetSystemMetrics", 0)), int32(chamar("GetSystemMetrics", 1))}
	if j := janelaDoJogo(pid); j != 0 {
		var r retangulo
		if ok, _, _ := user32.NewProc("GetWindowRect").Call(j, uintptr(unsafe.Pointer(&r))); ok != 0 && r.Dir-r.Esq > 300 {
			tela = r
		}
	}
	margem := (tela.Base - tela.Topo) / 60
	x, y := tela.Esq+margem, tela.Base-int32(h)-margem
	if centro {
		x = (tela.Esq + tela.Dir - int32(w)) / 2
	}
	return novaCamada(img, x, y)
}

// novaCamada abre uma janela com a imagem por cima de tudo, que não recebe cliques nem foco.
func novaCamada(img *image.RGBA, x, y int32) (uintptr, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	// WS_EX_LAYERED | TRANSPARENT | TOPMOST | TOOLWINDOW | NOACTIVATE, estilo WS_POPUP
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0x00080000|0x20|0x8|0x80|0x08000000, uintptr(unsafe.Pointer(classeAviso())), 0, 0x80000000,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, 0)
	if hwnd == 0 {
		return 0, err
	}
	if err := pintarAviso(hwnd, img, x, y); err != nil {
		chamar("DestroyWindow", hwnd)
		return 0, err
	}
	chamar("ShowWindow", hwnd, 8) // mostra sem ativar
	chamar("SetWindowPos", hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|swpNaoAtivar|swpMostrar)
	return hwnd, nil
}

// pintarAviso desenha ou redesenha o conteúdo da janela.
func pintarAviso(hwnd uintptr, img *image.RGBA, x, y int32) error {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	falhou := func(oque string) error { return errors.New(oque) }
	tdc := chamar("GetDC", 0)
	defer chamar("ReleaseDC", 0, tdc)
	dc, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(tdc)
	defer gdi32.NewProc("DeleteDC").Call(dc)
	cab := struct {
		Tam                    uint32
		L, A                   int32
		Planos, Bits           uint16
		Compr, TamImg          uint32
		PX, PY                 int32
		CoresUsadas, CoresImpo uint32
	}{Tam: 40, L: int32(w), A: -int32(h), Planos: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&cab)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return falhou("não foi possível criar a imagem do aviso")
	}
	defer gdi32.NewProc("DeleteObject").Call(bmp)
	px := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < h; i++ {
		l := img.Pix[i*img.Stride : i*img.Stride+w*4]
		for k := 0; k < len(l); k += 4 {
			d := px[i*w*4+k:]
			d[0], d[1], d[2], d[3] = l[k+2], l[k+1], l[k], l[k+3]
		}
	}
	antes, _, _ := gdi32.NewProc("SelectObject").Call(dc, bmp)
	defer gdi32.NewProc("SelectObject").Call(dc, antes)
	pos, tam, orig := [2]int32{x, y}, [2]int32{int32(w), int32(h)}, [2]int32{}
	mistura := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, opaco, com transparência por ponto
	if r, _, _ := user32.NewProc("UpdateLayeredWindow").Call(hwnd, tdc, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&tam)), dc,
		uintptr(unsafe.Pointer(&orig)), 0, uintptr(unsafe.Pointer(&mistura)), 2); r == 0 {
		return falhou("não foi possível desenhar o aviso")
	}
	return nil
}

func atenderMensagens() {
	var m mensagem
	for r := uintptr(1); r != 0; {
		if r, _, _ = user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r != 0 {
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

// vigiarCamadas mantém sobre o jogo, só enquanto ele está na frente, a luz do botão "Bot" e o
// escuro de quando está pausado.
func vigiarCamadas(a *App, p *partida) {
	runtime.LockOSThread() // as janelas pertencem a esta linha de execução
	defer runtime.UnlockOSThread()
	var luz, pausa uintptr
	fechar := func(h *uintptr) {
		if *h != 0 {
			chamar("DestroyWindow", *h)
			*h = 0
		}
	}
	defer fechar(&luz)
	defer fechar(&pausa)
	acesa, falhou := false, false
	for {
		select {
		case <-p.fim:
			return
		case <-time.After(50 * time.Millisecond):
		}
		atenderMensagens()
		pid, t := p.pid(), retangulo{}
		j := uintptr(0)
		if jogoNaFrente(pid) {
			j = janelaDoJogo(pid)
		}
		if j != 0 {
			if r, _, _ := user32.NewProc("GetWindowRect").Call(j, uintptr(unsafe.Pointer(&t))); r == 0 || t.Dir-t.Esq < 300 {
				j = 0
			}
		}
		var err error
		if d := p.sel.luz[2]; j == 0 || d < 4 || p.oculto.Load() {
			fechar(&luz)
		} else if on := a.botLigado(p); luz == 0 || on != acesa {
			cor := luzDesligado
			if on {
				cor = luzLigado
			}
			x, y := t.Esq+int32(p.sel.luz[0]-d/2), t.Topo+int32(p.sel.luz[1]-d/2)
			if acesa = on; luz == 0 {
				luz, err = novaCamada(imagemLuz(d, cor), x, y)
			} else {
				err = pintarAviso(luz, imagemLuz(d, cor), x, y)
			}
		}
		if j == 0 || !p.pausado.Load() {
			fechar(&pausa)
		} else if pausa == 0 && err == nil {
			cartao, _ := a.lerCartao(p, "avisopausa.png")
			topo := p.sel.barra
			if p.oculto.Load() {
				topo = 0
			}
			pausa, err = novaCamada(imagemPausa(int(t.Dir-t.Esq), int(t.Base-t.Topo)-topo, cartao), t.Esq, t.Topo+int32(topo))
		}
		if err != nil && !falhou {
			falhou = true
			a.log("sobre o jogo: %v", err)
		}
	}
}

type pedidoVolume struct {
	img   *image.RGBA
	pid   int
	tempo time.Duration
	erro  chan error
}

var pedidosVolume = sync.OnceValue(func() chan pedidoVolume {
	c := make(chan pedidoVolume, 32)
	go func() {
		runtime.LockOSThread() // a janela pertence a esta linha de execução
		var h uintptr
		var fim time.Time
		var x, y int32
		for {
			var p pedidoVolume
			if h == 0 {
				p = <-c
			} else {
				select {
				case p = <-c:
				case <-time.After(15 * time.Millisecond):
				}
				var m mensagem
				for r := uintptr(1); r != 0; {
					if r, _, _ = user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r != 0 {
						user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
					}
				}
			}
			if p.img != nil {
				var err error
				if h == 0 { // abre uma vez; depois só redesenha, sem piscar
					if h, err = janelaAviso(p.img, p.pid, true); err == nil {
						var r retangulo
						user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r)))
						x, y = r.Esq, r.Topo
					}
				} else {
					err = pintarAviso(h, p.img, x, y)
				}
				fim = time.Now().Add(p.tempo)
				p.erro <- err
			}
			if h != 0 && time.Now().After(fim) {
				chamar("DestroyWindow", h)
				h = 0
			}
		}
	}()
	return c
})

// mostrarVolume mostra a barra de volume no centro, embaixo, e a mantém enquanto muda.
func mostrarVolume(img *image.RGBA, pid int, tempo time.Duration) error {
	p := pedidoVolume{img, pid, tempo, make(chan error, 1)}
	pedidosVolume() <- p
	select {
	case err := <-p.erro:
		return err
	case <-time.After(3 * time.Second):
		return errors.New("a janela do volume não respondeu")
	}
}
