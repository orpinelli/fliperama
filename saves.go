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
	"sync/atomic"
	"time"
)

// partida é um jogo aberto. Por ela o Fliperama manda ordens ao RetroArch, como carregar um
// save, e reabre o emulador direto no save se ele não responder.
type partida struct {
	mu       sync.Mutex
	c        *exec.Cmd
	entrada  io.WriteCloser
	resposta chan string
	prova    atomic.Int64 // até este instante, uma captura confirma uma ordem, e não pede a lista
	reabrir  *exec.Cmd
	fim      chan struct{}
	retro    bool
	sis      string
	ultimo   int64  // data do save mais novo já anunciado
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
	p.saveNovo(a.saves()) // os que já existiam não são novidade
	for {
		select {
		case <-p.fim:
			return
		case <-time.After(80 * time.Millisecond):
		}
		if its, _ := os.ReadDir(a.dirPedido()); len(its) > 0 {
			time.Sleep(60 * time.Millisecond)
			limparPasta(a.dirPedido())
			if time.Now().UnixMilli() < p.prova.Swap(0) {
				select {
				case p.resposta <- "ok":
				default:
				}
				a.log("ordem confirmada pela captura")
				continue
			}
			a.mu.Lock()
			a.pedidos++
			a.verSaves = a.pedidos // cada pedido abre a lista de novo, mesmo que ela pareça aberta
			a.mu.Unlock()
			a.log("saves: lista pedida")
			go trazerFliperama(a, p.pid())
		}
		if s, ok := p.saveNovo(a.saves()); ok {
			go a.avisar(p, s)
		}
	}
}

func (p *partida) pid() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.c.Process.Pid
}

func (p *partida) ordem(s string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, err := io.WriteString(p.entrada, s+"\n")
	return err
}

// saveNovo diz se apareceu um save depois do último visto. Espera a imagem dele ficar pronta.
func (p *partida) saveNovo(l []Save) (Save, bool) {
	if len(l) == 0 || l[0].Quando <= p.ultimo {
		return Save{}, false
	}
	if !l[0].Imagem && time.Since(time.UnixMilli(l[0].Quando)) < 1500*time.Millisecond {
		return Save{}, false
	}
	p.ultimo = l[0].Quando
	return l[0], true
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
	arq := a.caminhoSave(p, v)
	if _, err := os.Stat(arq); err != nil {
		return ""
	}
	return arq
}

func (a *App) caminhoSave(p *partida, n int) string {
	ext := ".state"
	if n > 0 {
		ext += strconv.Itoa(n)
	}
	return filepath.Join(a.base, "saves", p.sis, "estados", p.conteudo+ext)
}

func (a *App) continuar() {
	a.mu.Lock()
	a.verSaves = 0
	p := a.partida
	a.mu.Unlock()
	if p != nil {
		trazerJogo(a, p.pid())
	}
}

// fecharJanela decide o que fazer quando o usuário fecha a janela do Fliperama. Com um jogo
// aberto, ela só volta para o jogo: sem o Fliperama, os botões ao lado dele parariam.
func (a *App) fecharJanela() bool {
	if p := a.partidaAtual(); p == nil {
		return true
	}
	a.log("janela fechada com jogo aberto: de volta ao jogo")
	atualizarTela()
	go a.continuar()
	return false
}

// sairDoJogo pede ao emulador que feche; se ele não atender, encerra.
func (a *App) sairDoJogo() {
	p := a.partidaAtual()
	if p == nil {
		return
	}
	a.mu.Lock()
	a.verSaves = 0
	a.mu.Unlock()
	if p.retro {
		p.ordem("QUIT")
	}
	go func() {
		select {
		case <-p.fim:
		case <-time.After(5 * time.Second):
			a.log("o emulador não fechou; encerrando")
			p.mu.Lock()
			p.c.Process.Kill()
			p.mu.Unlock()
		}
	}()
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
	// no Windows, a resposta escrita do RetroArch nem sempre chega; a captura pedida em seguida
	// prova que ele recebeu e cumpriu as ordens
	p.prova.Store(time.Now().Add(2500 * time.Millisecond).UnixMilli())
	err := p.ordem("LOAD_STATE_SLOT " + n)
	time.AfterFunc(300*time.Millisecond, func() { // em outro quadro, para não se perder na carga
		if p.prova.Load() != 0 {
			p.ordem("SCREENSHOT")
		}
	})
	if err == nil {
		select {
		case <-p.resposta:
			p.prova.Store(0)
			a.log("carregou o save %s", n)
			if i, e := os.Stat(a.arquivoSave(n)); e == nil {
				p.ordem("SHOW_MSG De volta ao save de " + i.ModTime().Format("02/01/2006 às 15:04"))
			}
			return nil
		case <-p.fim:
			return nil
		case <-time.After(2500 * time.Millisecond):
		}
	}
	p.prova.Store(0)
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
