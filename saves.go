package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// partida é um jogo aberto. Por ela o Fliperama manda ordens ao RetroArch, como carregar um
// save, e reabre o emulador direto no save se ele não responder.
type partida struct {
	mu       sync.Mutex
	c        *exec.Cmd
	entrada  io.WriteCloser
	resposta chan string
	reabrir  *exec.Cmd
	fim      chan struct{}
	retro    bool
	sis      string
	conteudo string // nome do jogo sem a extensão, usado nos arquivos de save
}

func (p *partida) abrirProcesso(c *exec.Cmd) error {
	var saida io.ReadCloser
	if p.retro {
		var err error
		if p.entrada, err = c.StdinPipe(); err != nil {
			return err
		}
		if saida, err = c.StdoutPipe(); err != nil {
			return err
		}
	}
	if err := c.Start(); err != nil {
		return err
	}
	p.c = c
	if saida != nil {
		go func() {
			// a confirmação do RetroArch chega sem quebra de linha
			buf := make([]byte, 32<<10)
			for {
				n, err := saida.Read(buf)
				if bytes.Contains(buf[:n], []byte("LOAD_STATE_SLOT")) {
					select {
					case p.resposta <- "ok":
					default:
					}
				}
				if err != nil {
					return
				}
			}
		}()
	}
	return nil
}

func (a *App) dirPedido() string { return filepath.Join(a.dirPainel(), "pedido") }

func (a *App) iniciar(c *exec.Cmd, s Sistema, j Jogo) (*partida, error) {
	arq := filepath.Base(j.caminho)
	p := &partida{retro: s.Emulador == "retroarch", sis: j.Sistema, conteudo: strings.TrimSuffix(arq, filepath.Ext(arq)),
		resposta: make(chan string, 1), fim: make(chan struct{})}
	limparPasta(a.dirPedido())
	if err := p.abrirProcesso(c); err != nil {
		return nil, err
	}
	if p.retro {
		go a.vigiarPedidos(p)
	}
	return p, nil
}

// esperar volta quando o jogo termina de verdade, e não quando é só reaberto em um save.
func (p *partida) esperar() error {
	defer close(p.fim)
	for {
		p.mu.Lock()
		c := p.c
		p.mu.Unlock()
		err := c.Wait()
		p.mu.Lock()
		n := p.reabrir
		p.reabrir = nil
		if n == nil {
			p.mu.Unlock()
			return err
		}
		err = p.abrirProcesso(n)
		p.mu.Unlock()
		if err != nil {
			return err
		}
	}
}

func limparPasta(d string) {
	its, _ := os.ReadDir(d)
	for _, it := range its {
		os.Remove(filepath.Join(d, it.Name()))
	}
}

// vigiarPedidos percebe o clique em "Meus saves": o RetroArch grava uma captura na pasta.
func (a *App) vigiarPedidos(p *partida) {
	for {
		select {
		case <-p.fim:
			return
		case <-time.After(80 * time.Millisecond):
		}
		if its, _ := os.ReadDir(a.dirPedido()); len(its) > 0 {
			time.Sleep(60 * time.Millisecond)
			limparPasta(a.dirPedido())
			a.mu.Lock()
			ja := a.verSaves
			a.verSaves = true
			a.mu.Unlock()
			if !ja {
				trazerFliperama()
			}
		}
	}
}

type Save struct {
	N      int   `json:"n"`
	Quando int64 `json:"quando"`
	Imagem bool  `json:"imagem"`
}

var reSave = regexp.MustCompile(`^\.state(\d{0,3})$`)

func (a *App) partidaAtual() *partida {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.partida
}

func (a *App) saves() []Save {
	l := []Save{}
	p := a.partidaAtual()
	if p == nil {
		return l
	}
	d := filepath.Join(a.base, "saves", p.sis, "estados")
	its, _ := os.ReadDir(d)
	for _, it := range its {
		m := []string(nil)
		if strings.HasPrefix(it.Name(), p.conteudo) {
			m = reSave.FindStringSubmatch(it.Name()[len(p.conteudo):])
		}
		i, err := it.Info()
		if m == nil || err != nil || i.Size() == 0 {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		_, err = os.Stat(filepath.Join(d, it.Name()+".png"))
		l = append(l, Save{n, i.ModTime().UnixMilli(), err == nil})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Quando > l[j].Quando })
	return l
}

// arquivoSave devolve o caminho do save n do jogo aberto, ou vazio se ele não existir.
func (a *App) arquivoSave(n string) string {
	v, err := strconv.Atoi(n)
	p := a.partidaAtual()
	if err != nil || v < 0 || v > 999 || p == nil {
		return ""
	}
	ext := ".state"
	if v > 0 {
		ext += strconv.Itoa(v)
	}
	arq := filepath.Join(a.base, "saves", p.sis, "estados", p.conteudo+ext)
	if _, err := os.Stat(arq); err != nil {
		return ""
	}
	return arq
}

func (a *App) continuar() {
	a.mu.Lock()
	a.verSaves = false
	p := a.partida
	a.mu.Unlock()
	if p != nil {
		p.mu.Lock()
		pid := p.c.Process.Pid
		p.mu.Unlock()
		trazerJogo(pid)
	}
}

func (a *App) carregarSave(n string) error {
	p := a.partidaAtual()
	if p == nil || a.arquivoSave(n) == "" {
		return errors.New("Esse save não existe mais.")
	}
	select { // descarta resposta antiga
	case <-p.resposta:
	default:
	}
	a.continuar()
	p.mu.Lock()
	_, err := io.WriteString(p.entrada, "LOAD_STATE_SLOT "+n+"\n")
	p.mu.Unlock()
	if err == nil {
		select {
		case <-p.resposta:
			a.log("carregou o save %s", n)
			return nil
		case <-p.fim:
			return nil
		case <-time.After(4 * time.Second):
		}
	}
	// sem resposta: fecha e abre de novo já nesse save
	a.log("o emulador não respondeu; reabrindo no save %s (%v)", n, err)
	p.mu.Lock()
	defer p.mu.Unlock()
	args := []string{}
	for i := 1; i < len(p.c.Args); i++ {
		if p.c.Args[i] == "-e" {
			i++
			continue
		}
		args = append(args, p.c.Args[i])
	}
	c := exec.Command(p.c.Path, append([]string{"-e", n}, args...)...)
	c.Dir = p.c.Dir
	p.reabrir = c
	return p.c.Process.Kill()
}
