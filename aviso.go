package main

import (
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// medidasAviso diz onde ficam a imagem do save (p) e a data (t) no cartão, e o tamanho de cada
// letra da folha de letras. Tudo vem da tela do Fliperama, que desenha o cartão.
type medidasAviso struct {
	PX, PY, PW, PH int
	TX, TY, CW, CH int
	Letras         string
	// cartão do volume: canto da barra e fim do número
	VX, VY, VTX, VTY int
}

func lerPNG(arq string) (image.Image, error) {
	f, err := os.Open(arq)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// cartaoSalvo monta o aviso de um save: a imagem do momento, a data e a hora.
func (a *App) cartaoSalvo(p *partida, miniatura string, quando time.Time) (*image.RGBA, error) {
	m := p.aviso
	fundo, err := lerPNG(filepath.Join(a.dirPainel(p.vaga), "avisofundo.png"))
	if err != nil {
		return nil, err
	}
	letras, err := lerPNG(filepath.Join(a.dirPainel(p.vaga), "avisoletras.png"))
	if err != nil {
		return nil, err
	}
	foto, err := lerPNG(miniatura)
	if err != nil {
		return nil, err
	}
	if m.PW < 1 || m.PH < 1 || m.CW < 1 || foto.Bounds().Empty() {
		return nil, errors.New("medidas do aviso inválidas")
	}
	c := image.NewRGBA(fundo.Bounds())
	draw.Draw(c, c.Bounds(), fundo, fundo.Bounds().Min, draw.Src)
	// imagem do save, inteira e centralizada no espaço dela
	fb := foto.Bounds()
	w, h := m.PW, m.PW*fb.Dy()/fb.Dx()
	if h > m.PH {
		w, h = m.PH*fb.Dx()/fb.Dy(), m.PH
	}
	ox, oy := m.PX+(m.PW-w)/2, m.PY+(m.PH-h)/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c.Set(ox+x, oy+y, foto.At(fb.Min.X+x*fb.Dx()/w, fb.Min.Y+y*fb.Dy()/h))
		}
	}
	x := m.TX
	for _, r := range quando.Format("02/01/2006 15:04") {
		if i := strings.IndexRune(m.Letras, r); i >= 0 {
			draw.Draw(c, image.Rect(x, m.TY, x+m.CW, m.TY+m.CH), letras, image.Pt(i*m.CW, 0), draw.Src)
		}
		x += m.CW
	}
	return c, nil
}

// cartaoComEspera tenta de novo enquanto o RetroArch ainda grava a imagem do save.
func (a *App) cartaoComEspera(p *partida, s Save, quando time.Time) (*image.RGBA, error) {
	c, err := a.cartaoSalvo(p, a.caminhoSave(p, s.N)+".png", quando)
	for i := 0; i < 20 && err != nil; i++ {
		time.Sleep(100 * time.Millisecond)
		c, err = a.cartaoSalvo(p, a.caminhoSave(p, s.N)+".png", quando)
	}
	return c, err
}

// avisar mostra o cartão por cima do jogo, sem tirar o foco dele. Se não for possível, usa uma
// mensagem de texto do próprio RetroArch.
func (a *App) avisar(p *partida, s Save) {
	quando := time.UnixMilli(s.Quando)
	c, err := a.cartaoComEspera(p, s, quando)
	if err == nil {
		err = mostrarAviso(c, p.pid(), 4*time.Second)
	}
	if err != nil {
		a.log("aviso de save: %v", err)
		p.ordem("SHOW_MSG Jogo salvo em " + quando.Format("02/01/2006 às 15:04"))
	}
}
