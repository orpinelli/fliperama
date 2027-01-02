package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"
)

// medidasAviso diz onde ficam a barra (v) e o fim do número (vt) no cartão do volume, e o tamanho de
// cada letra da folha de letras. Tudo vem da tela do Fliperama, que desenha os cartões.
type medidasAviso struct {
	CW, CH           int
	Letras           string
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

// lerCartao lê um cartão do painel já no formato das janelas.
func (a *App) lerCartao(p *partida, nome string) (*image.RGBA, error) {
	i, err := lerPNG(filepath.Join(a.dirPainel(p.vaga), nome))
	if err != nil {
		return nil, err
	}
	c := image.NewRGBA(image.Rect(0, 0, i.Bounds().Dx(), i.Bounds().Dy()))
	draw.Draw(c, c.Bounds(), i, i.Bounds().Min, draw.Src)
	return c, nil
}

// avisar mostra por um instante, no canto do jogo, que ele foi salvo.
func (a *App) avisar(p *partida) {
	c, err := a.lerCartao(p, "avisosalvo.png")
	if err == nil {
		err = mostrarAviso(c, p.pid(), 2*time.Second)
	}
	if err != nil {
		a.log("aviso de save: %v", err)
		p.ordem("SHOW_MSG Salvo")
	}
}

var (
	luzLigado    = color.RGBA{70, 214, 110, 255}
	luzDesligado = color.RGBA{236, 68, 78, 255}
)

// imagemLuz desenha a luz redonda do botão "Bot", com a borda suave.
func imagemLuz(d int, cor color.RGBA) *image.RGBA {
	c := image.NewRGBA(image.Rect(0, 0, d, d))
	r := float64(d) / 2
	for y := 0; y < d; y++ {
		for x := 0; x < d; x++ {
			f := min(1, max(0, r-math.Hypot(float64(x)+.5-r, float64(y)+.5-r)))
			c.SetRGBA(x, y, color.RGBA{uint8(float64(cor.R) * f), uint8(float64(cor.G) * f), uint8(float64(cor.B) * f), uint8(255 * f)})
		}
	}
	return c
}

// imagemPausa escurece o jogo e põe o cartão de "Jogo pausado" no meio.
func imagemPausa(l, h int, cartao *image.RGBA) *image.RGBA {
	c := image.NewRGBA(image.Rect(0, 0, l, h))
	draw.Draw(c, c.Bounds(), image.NewUniform(color.RGBA{0, 0, 0, 170}), image.Point{}, draw.Src)
	if cartao != nil {
		b := cartao.Bounds()
		draw.Draw(c, b.Add(image.Pt((l-b.Dx())/2, (h-b.Dy())/2)), cartao, image.Point{}, draw.Over)
	}
	return c
}

// botLigado lê a escolha que o núcleo do DS guarda: uma para o jogo original e outra para o mod, que
// começa ligado.
func (a *App) botLigado(p *partida) bool {
	_, err := os.Stat(filepath.Join(a.base, "saves", p.sis, "atualizar", p.conteudo+".json"))
	mod := err == nil
	if b, err := os.ReadFile(filepath.Join(a.base, "bios", "fliperama-bot.txt")); err == nil && len(b) >= 2 {
		if mod {
			return b[1] == '1'
		}
		return b[0] == '1'
	}
	return mod
}
