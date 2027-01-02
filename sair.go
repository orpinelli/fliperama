package main

import (
	"regexp"
	"strconv"
	"time"
)

// Dá para ter dois jogos abertos. Fechar um deles passa por uma confirmação do Fliperama; apertar
// Esc de novo também fecha.

const maxJogos = 2

// O RetroArch não avisa quando pedem para sair. O botão "Sair" e a tecla dele acionam, então, uma
// função que o Fliperama não usa, a de reproduzir uma gravação de comandos: como não há nenhuma, o
// RetroArch só escreve isto no registro.
const (
	botaoSair = "play_replay"
	marcaSair = "[Replay] "
)

// Pelo mesmo motivo, "Pausar" e "Ocultar" mudam o número da gravação, que o Fliperama também não
// usa: um aumenta e o outro diminui, e o RetroArch escreve o número novo no registro. Ele começa em 0
// e dá a volta entre -1 e 999.
const botaoPausa = "replay_slot_increase"

var reGravacao = regexp.MustCompile(`\[Replay\] [^\n]*: (-?\d+)`)

type aberto struct {
	ID      string `json:"id"`
	Pausado bool   `json:"pausado"`
	Retro   bool   `json:"retro"`
	Atual   bool   `json:"atual"`
}

// abertos lista os jogos abertos. Chamada com a.mu travado.
func (a *App) abertos() []aberto {
	l := []aberto{}
	for _, p := range a.partidas {
		l = append(l, aberto{p.id, p.pausado.Load(), p.retro, p == a.partida})
	}
	return l
}

// vagaLivre é o menor lugar sem jogo; maxJogos quando não há. Chamada com a.mu travado.
func (a *App) vagaLivre() int {
	usada := [maxJogos]bool{}
	for _, p := range a.partidas {
		usada[p.vaga] = true
	}
	for i, u := range usada {
		if !u {
			return i
		}
	}
	return maxJogos
}

// focar escolhe de qual jogo aberto a tela está tratando; sem nome, fica o atual.
func (a *App) focar(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.partidas {
		if p.id == id {
			a.partida = p
		}
	}
}

// alternarPausa pausa o jogo, ou o faz andar, a pedido do usuário.
func (a *App) alternarPausa(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.partidas {
		if p.id == id {
			p.pausado.Store(!p.pausado.Load())
		}
	}
}

// pedirSair abre a confirmação. O segundo pedido seguido, antes de ela aparecer, já fecha.
func (a *App) pedirSair(p *partida) {
	a.mu.Lock()
	denovo := a.partida == p && a.verSair != 0
	if !denovo {
		a.pedidos++
		a.partida, a.verSaves, a.verSair = p, 0, a.pedidos
	}
	n, repetida := a.verSair, denovo && time.Since(p.pediuSair) < 150*time.Millisecond
	if !repetida {
		p.pediuSair = time.Now()
	}
	a.mu.Unlock()
	if repetida { // o RetroArch às vezes escreve mais de uma linha por toque
		return
	}
	if denovo {
		a.log("sair: confirmado pela tecla")
		a.sairDoJogo()
		return
	}
	a.log("sair: confirmação pedida")
	atualizarTela() // a tela monta a pergunta e chama mostrarSelecao
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.mu.Lock()
		esperando := a.verSair == n && p.sel.pedido != n
		a.mu.Unlock()
		if esperando {
			a.log("sair: a tela demorou")
			trazerFliperama(a, p.pid())
		}
	}()
}

// escolherOutro mostra a janela inteira do Fliperama, com o jogo atual atrás.
func (a *App) escolherOutro() {
	a.mu.Lock()
	a.verSaves, a.verSair = 0, 0
	a.mu.Unlock()
	mostrarFliperama()
}

// lerGravacao entende os botões "Pausar" e "Ocultar" no registro do RetroArch, e devolve o que
// sobra dele, para não confundir com o pedido de fechar.
func (a *App) lerGravacao(p *partida, s string) string {
	for _, m := range reGravacao.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.Atoi(m[1])
		if d := (n - p.gravacao + 1001) % 1001; d > 0 && d < 500 {
			p.pausado.Store(!p.pausado.Load())
			a.log("pausa: %v", p.pausado.Load())
		} else if d != 0 {
			p.oculto.Store(!p.oculto.Load())
		}
		p.gravacao = n
	}
	return reGravacao.ReplaceAllString(s, "")
}

// perguntando diz se a lista de saves ou a pergunta de fechar está aberta sobre este jogo.
func (a *App) perguntando(p *partida) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.partida == p && a.verSaves+a.verSair != 0
}

// vigiarPausa pausa o jogo quando o usuário pede e enquanto ele responde a uma pergunta do
// Fliperama. Trocar de janela não pausa.
func (a *App) vigiarPausa(p *partida) {
	jaApareceu, pausei, pid := false, false, 0
	for {
		select {
		case <-p.fim:
			return
		case <-time.After(60 * time.Millisecond):
		}
		if n := p.pid(); n != pid { // foi reaberto em um save
			jaApareceu, pausei, pid = false, false, n
		}
		frente := jogoNaFrente(pid)
		jaApareceu = jaApareceu || frente
		if quer := jaApareceu && (p.pausado.Load() || !frente && a.perguntando(p)); quer != pausei && p.pausar(quer) {
			pausei = quer
		}
	}
}

// pausar pausa o jogo ou o faz andar. O RetroArch só tem a ordem que alterna entre os dois, e
// perguntar como ele está (GET_STATUS) derruba alguns núcleos. Já "avançar um quadro" sempre termina
// em pausa; depois dela, alternar sempre faz andar. A pausa dela, porém, não atende a botão nenhum:
// para valer, é preciso alternar mais uma vez.
func (p *partida) pausar(sim bool) bool {
	ok := p.atento() && p.ordem("FRAMEADVANCE") == nil && p.atento() && p.ordem("PAUSE_TOGGLE") == nil && p.atento()
	return ok && (!sim || p.ordem("PAUSE_TOGGLE") == nil && p.atento())
}

// atento espera o RetroArch cumprir as ordens já dadas: ele as lê em sequência, e VERSION só responde.
func (p *partida) atento() bool {
	time.Sleep(40 * time.Millisecond) // duas ordens no mesmo quadro contariam como uma
	select {                          // descarta resposta antiga
	case <-p.versao:
	default:
	}
	if p.ordem("VERSION") != nil {
		return false
	}
	select {
	case <-p.versao:
		return true
	case <-time.After(2 * time.Second):
	case <-p.fim:
	}
	return false
}
