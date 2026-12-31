package main

import (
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

type aberto struct {
	ID    string `json:"id"`
	Solto bool   `json:"solto"` // continua rodando em segundo plano
	Retro bool   `json:"retro"`
	Atual bool   `json:"atual"`
}

// abertos lista os jogos abertos. Chamada com a.mu travado.
func (a *App) abertos() []aberto {
	l := []aberto{}
	for _, p := range a.partidas {
		l = append(l, aberto{p.id, p.solto.Load(), p.retro, p == a.partida})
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

// soltar alterna entre pausar o jogo e deixá-lo rodando quando ele não está na frente.
func (a *App) soltar(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.partidas {
		if p.id == id {
			p.solto.Store(!p.solto.Load())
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

// vigiarFrente pausa o jogo quando outra janela está na frente, salvo se ele estiver solto, e o faz
// andar de novo quando volta.
func (a *App) vigiarFrente(p *partida) {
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
		if quer := jaApareceu && !frente && !p.solto.Load(); quer != pausei && p.pausar(quer) {
			pausei = quer
		}
	}
}

// pausar pausa o jogo ou o faz andar. O RetroArch só tem a ordem que alterna entre os dois, e
// perguntar como ele está (GET_STATUS) derruba alguns núcleos. Já "avançar um quadro" sempre termina
// em pausa; depois dela, alternar sempre faz andar.
func (p *partida) pausar(sim bool) bool {
	if !p.atento() || p.ordem("FRAMEADVANCE") != nil || !p.atento() {
		return false
	}
	return sim || p.ordem("PAUSE_TOGGLE") == nil && p.atento()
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
