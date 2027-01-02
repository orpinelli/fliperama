package main

import (
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// O volume do Fliperama vai de 0 a 100, de 5 em 5, e vale para a próxima vez. O RetroArch só
// conhece passos de 0,5 dB e avisa cada um no registro dele; daqui, cada toque do usuário vira
// um passo de 5 e o RetroArch recebe as ordens que faltam para chegar lá.

const passoVolume = 5

type volume struct {
	pct         int
	atual, alvo float64 // em dB
}

func dbDoVolume(pct int) float64 {
	if pct <= 0 {
		return -50 // inaudível
	}
	return math.Round(40*math.Log10(float64(pct)/100)) / 2
}

func novoVolume(pct int) volume {
	d := dbDoVolume(pct)
	return volume{pct, d, d}
}

// mudou registra o valor informado pelo RetroArch e diz se foi um toque do usuário: tudo o que
// não for um passo em direção ao alvo.
func (v *volume) mudou(db float64) bool {
	passo, falta := db-v.atual, v.alvo-v.atual
	v.atual = db
	if passo == 0 || passo*falta > 0 && math.Abs(passo) <= math.Abs(falta) {
		return false
	}
	if passo > 0 {
		v.pct += passoVolume
	} else {
		v.pct -= passoVolume
	}
	v.pct = max(0, min(100, v.pct))
	v.alvo = dbDoVolume(v.pct)
	return true
}

func (d *Dados) volume() int {
	if d.Volume == nil {
		return 100
	}
	return max(0, min(100, *d.Volume))
}

var reVolume = regexp.MustCompile(`\[Audio\][^\n]*?(-?\d+\.\d) dB`)

func (a *App) registroRetroarch(vaga int) string {
	return filepath.Join(a.dirVaga("registro", vaga), "retroarch.log")
}

// guardarRegistro separa o registro da partida anterior, para investigar falhas.
func (a *App) guardarRegistro(vaga int) {
	arq := a.registroRetroarch(vaga)
	os.Rename(arq, strings.TrimSuffix(arq, ".log")+"-anterior.log")
}

// vigiarRegistro acompanha, até o jogo fechar, o que o RetroArch conta no registro dele: o volume
// e os botões "Sair", "Pausar" e "Ocultar".
func (a *App) vigiarRegistro(p *partida) {
	a.mu.Lock()
	v := novoVolume(a.dados.volume())
	a.mu.Unlock()
	var arq *os.File
	defer func() {
		if arq != nil {
			arq.Close()
		}
	}()
	resto, proxima, salvar := "", time.Time{}, time.Time{}
	guardar := func() {
		n := v.pct
		a.mu.Lock()
		a.dados.Volume = &n
		a.salvar()
		a.mu.Unlock()
		salvar = time.Time{}
	}
	buf := make([]byte, 16<<10)
	for {
		select {
		case <-p.fim:
			if !salvar.IsZero() {
				guardar()
			}
			return
		case <-time.After(16 * time.Millisecond):
		}
		if arq == nil {
			var err error
			if arq, err = os.Open(a.registroRetroarch(p.vaga)); err != nil {
				arq = nil
				continue
			}
		}
		for {
			n, err := arq.Read(buf)
			resto += string(buf[:n])
			if err != nil || n == 0 {
				if err != nil && err != io.EOF {
					return
				}
				break
			}
		}
		fim := strings.LastIndexByte(resto, '\n') + 1
		tocou := false
		for _, m := range reVolume.FindAllStringSubmatch(resto[:fim], -1) {
			if db, err := strconv.ParseFloat(m[1], 64); err == nil && v.mudou(db) {
				tocou = true
			}
		}
		if strings.Contains(a.lerGravacao(p, resto[:fim]), marcaSair) {
			a.pedirSair(p)
		}
		resto = resto[fim:]
		agora := time.Now()
		if tocou {
			go a.avisarVolume(p, v.pct)
			salvar = agora.Add(time.Second)
		}
		if !salvar.IsZero() && agora.After(salvar) {
			guardar()
		}
		falta := math.Round((v.alvo - v.atual) * 2)
		if falta == 0 || agora.Before(proxima) {
			continue
		}
		if falta > 0 {
			p.ordem("VOLUME_UP")
		} else {
			p.ordem("VOLUME_DOWN")
		}
		if math.Abs(falta) <= 4 { // perto do fim, um passo por vez, para não passar do alvo
			proxima = agora.Add(70 * time.Millisecond)
		}
	}
}

// avisarVolume mostra a barra de volume por cima do jogo.
func (a *App) avisarVolume(p *partida, pct int) {
	c, err := a.cartaoVolume(p, pct)
	if err == nil {
		err = mostrarVolume(c, p.pid(), 1500*time.Millisecond)
	}
	if err != nil {
		p.ordem("SHOW_MSG Volume " + strconv.Itoa(pct))
	}
}

func (a *App) cartaoVolume(p *partida, pct int) (*image.RGBA, error) {
	m := p.aviso
	var imgs [3]image.Image
	for i, n := range []string{"volumefundo.png", "volumebarra.png", "avisoletras.png"} {
		var err error
		if imgs[i], err = lerPNG(filepath.Join(a.dirPainel(p.vaga), n)); err != nil {
			return nil, err
		}
	}
	c := image.NewRGBA(imgs[0].Bounds())
	draw.Draw(c, c.Bounds(), imgs[0], image.Point{}, draw.Src)
	b := imgs[1].Bounds()
	draw.Draw(c, image.Rect(m.VX, m.VY, m.VX+b.Dx()*pct/100, m.VY+b.Dy()), imgs[1], image.Point{}, draw.Src)
	t := strconv.Itoa(pct)
	x := m.VTX - len(t)*m.CW
	for _, r := range t {
		i := strings.IndexRune(m.Letras, r)
		draw.Draw(c, image.Rect(x, m.VTY, x+m.CW, m.VTY+m.CH), imgs[2], image.Pt(i*m.CW, 0), draw.Src)
		x += m.CW
	}
	return c, nil
}
