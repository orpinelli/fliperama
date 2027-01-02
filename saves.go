package main

import (
	"bytes"
	"errors"
	"net"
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
	id        string // o jogo
	vaga      int    // lugar entre os jogos abertos: separa os arquivos de cada um
	aviso     medidasAviso
	sel       selecao
	pediuSair time.Time     // último pedido para fechar
	pausado   atomic.Bool   // o usuário pausou
	oculto    atomic.Bool   // o usuário escondeu a barra de botões
	gravacao  int           // último número lido por lerGravacao
	versao    chan struct{} // o RetroArch respondeu
	mu        sync.Mutex
	c         *exec.Cmd
	canal     *net.UDPConn // ordens ao RetroArch
	resposta  chan string
	reabrir   *exec.Cmd
	fim       chan struct{}
	retro     bool
	sis       string
	ultimo    int64  // data do save mais novo já anunciado
	conteudo  string // nome do jogo sem a extensão, usado nos arquivos de save
}

func (p *partida) abrirProcesso(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	p.c = c
	return nil
}

// portaLivre escolhe uma porta para as ordens ao RetroArch. A versão oficial dele para Windows
// não lê ordens pela entrada padrão, só pela rede; aqui, a conversa fica dentro do computador.
func portaLivre() int {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return 55355 // a de fábrica
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

// ouvir recebe as confirmações do RetroArch até a partida acabar.
func (p *partida) ouvir() {
	buf := make([]byte, 4096)
	for {
		n, err := p.canal.Read(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // o emulador ainda não abriu a porta, ou já fechou
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if n > 0 && buf[0] >= '0' && buf[0] <= '9' { // resposta de VERSION
			select {
			case p.versao <- struct{}{}:
			default:
			}
		}
		if bytes.HasPrefix(buf[:n], []byte("LOAD_STATE_SLOT")) {
			select {
			case p.resposta <- "ok":
			default:
			}
		}
	}
}

func (a *App) dirPedido(vaga int) string { return filepath.Join(a.dirPainel(vaga), "pedido") }

func (a *App) iniciar(c *exec.Cmd, s Sistema, j Jogo, vaga int) (*partida, error) {
	arq := filepath.Base(j.caminho)
	p := &partida{id: j.ID, vaga: vaga, aviso: a.aviso, sel: a.selecao, versao: make(chan struct{}, 1), retro: s.Emulador == "retroarch", sis: j.Sistema, conteudo: strings.TrimSuffix(arq, filepath.Ext(arq)),
		resposta: make(chan string, 1), fim: make(chan struct{})}
	limparPasta(a.dirPedido(p.vaga))
	if p.retro {
		var err error
		if p.canal, err = net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: a.porta}); err != nil {
			return nil, err
		}
	}
	if p.retro {
		a.guardarRegistro(vaga)
	}
	if err := p.abrirProcesso(c); err != nil {
		if p.canal != nil {
			p.canal.Close()
		}
		return nil, err
	}
	if p.retro {
		go p.ouvir()
		go a.vigiarRegistro(p)
		go a.vigiarPausa(p)
		go vigiarCamadas(a, p)
		go a.vigiarPedidos(p)
	}
	return p, nil
}

// esperar volta quando o jogo termina de verdade, e não quando é só reaberto em um save.
func (p *partida) esperar() error {
	defer func() {
		close(p.fim)
		if p.canal != nil {
			p.canal.Close()
		}
	}()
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
	p.saveNovo(a.savesDe(p)) // os que já existiam não são novidade
	for {
		select {
		case <-p.fim:
			return
		case <-time.After(80 * time.Millisecond):
		}
		if its, _ := os.ReadDir(a.dirPedido(p.vaga)); len(its) > 0 {
			time.Sleep(60 * time.Millisecond)
			limparPasta(a.dirPedido(p.vaga))
			a.mu.Lock()
			a.pedidos++
			a.partida, a.verSair = p, 0
			a.verSaves = a.pedidos // cada pedido abre a lista de novo, mesmo que ela pareça aberta
			pedido := a.pedidos
			a.mu.Unlock()
			a.log("saves: lista pedida")
			atualizarTela() // a tela monta a lista e chama mostrarSelecao
			go func(n int) {
				time.Sleep(1200 * time.Millisecond)
				a.mu.Lock()
				esperando := a.verSaves == n && p.sel.pedido != n
				a.mu.Unlock()
				if esperando {
					a.log("saves: a tela demorou")
					trazerFliperama(a, p.pid())
				}
			}(pedido)
		}
		if s, ok := p.saveNovo(a.savesDe(p)); ok {
			a.log("save %d guardado", s.N)
			go a.avisar(p)
		}
	}
}

func (p *partida) pid() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.c.Process.Pid
}

func (p *partida) ordem(s string) error {
	if p.canal == nil {
		return errors.New("este emulador não recebe ordens")
	}
	_, err := p.canal.Write([]byte(s))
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

func (a *App) saves() []Save { return a.savesDe(a.partidaAtual()) }

func (a *App) savesDe(p *partida) []Save {
	l := []Save{}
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
	a.verSaves, a.verSair = 0, 0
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
	a.verSaves, a.verSair = 0, 0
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
	p.pausado.Store(false)
	a.continuar()
	inicio, err := time.Now(), p.ordem("LOAD_STATE_SLOT "+n)
	if err == nil {
		select {
		case <-p.resposta:
			a.log("carregou o save %s em %d ms", n, time.Since(inicio).Milliseconds())
			if i, e := os.Stat(a.arquivoSave(n)); e == nil {
				p.ordem("SHOW_MSG De volta ao save de " + i.ModTime().Format("02/01/2006 às 15:04"))
			}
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

// selecao é a lista de saves que abre junto do botão "Meus saves", como um seletor.
type selecao struct {
	X, Topo, Base int // canto esquerdo, topo e base do botão, em pontos da tela
	L, A          int // tamanho pedido pela tela
	pedido        int
	centro        bool   // no meio da tela, e não junto do botão
	luz           [3]int // ver painel
	barra         int
}

// mostrarSelecao é chamada pela tela quando a lista já está desenhada.
func (a *App) mostrarSelecao(tam string) {
	l, h, _ := strings.Cut(tam, ",")
	p := a.partidaAtual()
	if p == nil {
		return
	}
	a.mu.Lock()
	p.sel.L, _ = strconv.Atoi(l)
	p.sel.A, _ = strconv.Atoi(h)
	p.sel.pedido, p.sel.centro = max(a.verSaves, a.verSair), a.verSair > 0
	a.mu.Unlock()
	trazerFliperama(a, p.pid())
}

// lugar calcula onde a lista fica: embaixo do botão ou, se não couber, em cima dele.
func (s selecao) lugar(lt, at int) (x, y, l, h int) {
	const folga = 6
	l, h = min(s.L, lt-2*folga), s.A
	if s.centro {
		h = min(h, at-2*folga)
		return (lt - l) / 2, (at - h) / 2, l, h
	}
	x = max(folga, min(s.X, lt-l-folga))
	if baixo, cima := at-s.Base-2*folga, s.Topo-2*folga; h <= baixo || baixo >= cima {
		return x, s.Base + folga, l, min(h, baixo)
	} else {
		h = min(h, cima)
		return x, s.Topo - folga - h, l, h
	}
}
