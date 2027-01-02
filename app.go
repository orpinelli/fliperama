package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web sistemas.json nucleos/melondsds.gz
var arquivos embed.FS

type Dados struct {
	Favoritos map[string]bool  `json:"favoritos"`
	Ultima    map[string]int64 `json:"ultima"`
	Segundos  map[string]int64 `json:"segundos"`
	// teclas escolhidas pelo usuário: videogame (ou "atalhos"), botão, tecla
	Teclas map[string]map[string]string `json:"teclas,omitempty"`
	// programa que já ganhou um atalho no Menu Iniciar
	Atalho string `json:"atalho,omitempty"`
	// volume dos jogos, de 0 a 100; vazio vale 100
	Volume *int `json:"volume,omitempty"`
	// situação do núcleo próprio de DS neste computador
	Nucleo situacaoNucleo `json:"nucleo"`
}

type App struct {
	mu       sync.Mutex
	base     string
	cat      Catalogo
	dados    Dados
	jogos    map[string]Jogo
	inst     Instalacao
	partidas []*partida // jogos abertos agora, no máximo maxJogos
	erro     string
	chave    string
	logf     *os.File

	errosInst      map[string]string // protegido por inst
	capasMu        sync.Mutex
	capasTentadas  map[string]bool
	capasVer       int          // protegido por mu
	painelVp       *[4]int      // idem
	painelPronto   bool         // idem
	aviso          medidasAviso // idem
	selecao        selecao      // idem
	falhasSeguidas int          // idem: aberturas do núcleo próprio que falharam agora
	verSaves       int          // idem: número do último pedido da lista de saves; 0 quando fechada
	verSair        int          // idem: número do último pedido para fechar o jogo; 0 quando não há
	pedidos        int          // idem
	porta          int          // idem: porta das ordens ao RetroArch
	usandoNucleo   string       // idem: versão do núcleo próprio em uso
	pad            string       // idem: controle conectado
	partida        *partida     // idem: o jogo de que a tela está tratando, entre os abertos
	impMu          sync.Mutex   // uma importação por vez
	impSeq         int
	pendentes      map[string]*sessao
	imp            struct {
		sync.Mutex
		Importacao
	}
}

func novoApp(base string) (*App, error) {
	a := &App{base: base, jogos: map[string]Jogo{}, pendentes: map[string]*sessao{}, errosInst: map[string]string{}, capasTentadas: map[string]bool{}}
	a.logf, _ = os.Create(filepath.Join(base, "fliperama.log"))
	b, _ := arquivos.ReadFile("sistemas.json")
	if ext, err := os.ReadFile(filepath.Join(base, "sistemas.json")); err == nil {
		b = ext // permite acrescentar videogames sem refazer o programa
	}
	if err := json.Unmarshal(b, &a.cat); err != nil {
		return nil, fmt.Errorf("sistemas.json: %w", err)
	}
	pastas := []string{"imagens/entrada", "imagens/logos", "bios", "saves", "emuladores", pastaNovos}
	for _, s := range a.cat.Sistemas {
		pastas = append(pastas, "jogos/"+s.ID, "imagens/capas/"+s.ID)
	}
	for _, p := range pastas {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(p)), 0o755); err != nil {
			return nil, err
		}
	}
	a.restaurarSessoes()
	if b, err := os.ReadFile(a.arqDados()); err == nil {
		if e := json.Unmarshal(b, &a.dados); e != nil { // não perde o arquivo se ele estiver estragado
			os.Rename(a.arqDados(), a.arqDados()+".estragado")
		}
	}
	if a.dados.Favoritos == nil {
		a.dados.Favoritos = map[string]bool{}
	}
	if a.dados.Ultima == nil {
		a.dados.Ultima = map[string]int64{}
	}
	if a.dados.Segundos == nil {
		a.dados.Segundos = map[string]int64{}
	}
	k := make([]byte, 16)
	rand.Read(k)
	a.chave = hex.EncodeToString(k)
	return a, nil
}

func (a *App) arqDados() string { return filepath.Join(a.base, "dados.json") }

func (a *App) log(f string, v ...any) {
	if a.logf != nil {
		fmt.Fprintf(a.logf, time.Now().Format("15:04:05 ")+f+"\n", v...)
	}
}

func (a *App) salvar() {
	b, _ := json.MarshalIndent(a.dados, "", "  ")
	tmp := a.arqDados() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		os.Rename(tmp, a.arqDados())
	}
}

func (a *App) sistema(id string) (Sistema, bool) {
	for _, s := range a.cat.Sistemas {
		if s.ID == id {
			return s, true
		}
	}
	return Sistema{}, false
}

type Estado struct {
	Empresas   []Empresa         `json:"empresas"`
	Sistemas   []Sistema         `json:"sistemas"`
	Jogos      []Jogo            `json:"jogos"`
	Emuladores []Emulador        `json:"emuladores"`
	Base       string            `json:"base"`
	Atalhos    map[string]string `json:"atalhos"`
	Erro       string            `json:"erro"`
}

func (a *App) estado() Estado {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := Estado{Base: a.base, Atalhos: a.atalhos(), Jogos: []Jogo{}}
	logos := indiceImagens(filepath.Join(a.base, "imagens", "logos"))
	url := func(p, n string) string { return "img/" + p + "/" + escapar(n) }
	for _, x := range a.cat.Empresas {
		n := logos[chave(x.ID)]
		if n == "" {
			n = logos[chave(x.Nome)]
		}
		if n != "" {
			x.Logo = url("logos", n)
		}
		e.Empresas = append(e.Empresas, x)
	}
	a.jogos = map[string]Jogo{}
	for _, s := range a.cat.Sistemas {
		if n := logos[chave(s.ID)]; n != "" {
			s.Logo = url("logos", n)
		}
		s.Controle = a.controleDe(s.ID)
		e.Sistemas = append(e.Sistemas, s)
		capas := indiceImagens(filepath.Join(a.base, "imagens", "capas", s.ID))
		for _, j := range varrer(filepath.Join(a.base, "jogos"), s) {
			n := capas[chave(j.Capa)]
			if n == "" {
				n = capas[chave(j.Nome)]
			}
			j.Capa = ""
			if n != "" {
				j.Capa = url("capas/"+s.ID, n)
			}
			j.Favorito = a.dados.Favoritos[j.ID]
			j.Ultima = a.dados.Ultima[j.ID]
			j.Minutos = a.dados.Segundos[j.ID] / 60
			a.jogos[j.ID] = j
			e.Jogos = append(e.Jogos, j)
		}
	}
	for _, m := range emuladores {
		exe := a.caminhoExe(&m)
		m.Pronto = exe != ""
		a.inst.Lock()
		m.Erro = a.errosInst[m.ID]
		a.inst.Unlock()
		if m.ID == "retroarch" && m.Pronto {
			if _, err := os.Stat(a.sysDolphin()); err != nil {
				m.Pronto, m.Parcial = false, true
			}
			for _, s := range a.cat.Sistemas {
				if s.Emulador == "retroarch" {
					if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "cores", s.Nucleo+"_libretro.dll")); err != nil {
						m.Pronto, m.Parcial = false, true
					}
				}
			}
		}
		e.Emuladores = append(e.Emuladores, m)
	}
	return e
}

func escapar(s string) string {
	const hx = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hx[c>>4])
			b.WriteByte(hx[c&15])
		}
	}
	return b.String()
}

func (a *App) jogar(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.partidas {
		if p.id == id { // já está aberto: volta para ele
			a.partida, a.verSaves, a.verSair = p, 0, 0
			go trazerJogo(a, p.pid())
			return nil
		}
	}
	j, ok := a.jogos[id]
	if !ok {
		return fmt.Errorf("Não encontrei esse jogo. Atualize a lista.")
	}
	s, _ := a.sistema(j.Sistema)
	if s.Emulador == "windows" { // jogo de PC: abre o atalho e segue; o Windows cuida do resto
		if err := abrir(j.caminho); err != nil {
			return fmt.Errorf("O atalho não abriu. Confira se o jogo ainda está instalado.")
		}
		a.dados.Ultima[id] = time.Now().Unix()
		a.salvar()
		return nil
	}
	if len(a.partidas) >= maxJogos {
		return fmt.Errorf("Já há dois jogos abertos. Feche um deles para abrir outro.")
	}
	vaga := a.vagaLivre()
	c, err := a.comando(s, j, vaga)
	if err != nil {
		return err
	}
	a.log("abrindo %v", c.Args)
	pt, err := a.iniciar(c, s, j, vaga)
	if err != nil {
		return fmt.Errorf("O emulador não abriu: %v", err)
	}
	a.partidas = append(a.partidas, pt)
	a.erro, a.partida, a.verSaves, a.verSair = "", pt, 0, 0
	inicio := time.Now()
	a.dados.Ultima[id] = inicio.Unix()
	a.salvar()
	go func() {
		err := pt.esperar()
		durou := time.Since(inicio)
		a.mu.Lock()
		a.partidas = slices.DeleteFunc(a.partidas, func(p *partida) bool { return p == pt })
		if a.partida == pt {
			a.partida, a.verSaves, a.verSair = nil, 0, 0
			if len(a.partidas) > 0 {
				a.partida = a.partidas[0]
			}
		}
		a.dados.Segundos[id] += int64(durou.Seconds())
		if err != nil && durou < 8*time.Second {
			a.erro = "O emulador fechou logo ao abrir. Confira se o jogo está completo e se a BIOS está na pasta."
		}
		a.salvar()
		denovo := s.ID == "nds" && a.usandoNucleo != "" && a.conferirNucleo(err != nil, durou)
		if denovo {
			a.painelPronto, a.erro = a.painelVp != nil, ""
		}
		if !denovo {
			a.falhasSeguidas = 0
		}
		a.salvar()
		a.mu.Unlock()
		a.log("fechou %s após %s: %v", id, durou.Round(time.Second), err)
		if denovo {
			a.log("o jogo falhou logo ao abrir; tentando de novo")
			if err := a.jogar(id); err == nil {
				return
			}
		}
		voltarAoFliperama()
	}()
	return nil
}

func (a *App) rotas() http.Handler {
	m := http.NewServeMux()
	web := http.FileServer(http.FS(arquivos))
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/web/"
		web.ServeHTTP(w, r)
	})
	m.Handle("GET /img/", http.StripPrefix("/img/", http.FileServer(http.Dir(filepath.Join(a.base, "imagens")))))
	resp := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	}
	falha := func(w http.ResponseWriter, err error) {
		w.WriteHeader(400)
		resp(w, map[string]string{"erro": err.Error()})
	}
	corpo := func(r *http.Request) string {
		var v struct{ ID string }
		json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(&v)
		return v.ID
	}
	m.HandleFunc("GET /painel.js", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/web/painel.js"
		web.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /api/saves", func(w http.ResponseWriter, r *http.Request) { resp(w, a.saves()) })
	m.HandleFunc("GET /api/miniatura", func(w http.ResponseWriter, r *http.Request) {
		if arq := a.arquivoSave(r.URL.Query().Get("n")); arq != "" {
			http.ServeFile(w, r, arq+".png")
			return
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("POST /api/carregar", func(w http.ResponseWriter, r *http.Request) {
		if err := a.carregarSave(corpo(r)); err != nil {
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/sair", func(w http.ResponseWriter, r *http.Request) { a.focar(corpo(r)); a.sairDoJogo(); resp(w, true) })
	m.HandleFunc("POST /api/tecla", func(w http.ResponseWriter, r *http.Request) {
		var v struct{ Sis, Bot, Tecla string }
		json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<12)).Decode(&v)
		err := error(nil)
		if v.Tecla == "" {
			err = a.restaurarTeclas(v.Sis)
		} else {
			err = a.mudarTecla(v.Sis, v.Bot, v.Tecla)
		}
		if err != nil {
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/bluetooth", func(w http.ResponseWriter, r *http.Request) { abrir("ms-settings:bluetooth"); resp(w, true) })
	m.HandleFunc("POST /api/continuar", func(w http.ResponseWriter, r *http.Request) { a.focar(corpo(r)); a.continuar(); resp(w, true) })
	m.HandleFunc("POST /api/pausar", func(w http.ResponseWriter, r *http.Request) { a.alternarPausa(corpo(r)); resp(w, true) })
	m.HandleFunc("POST /api/outro", func(w http.ResponseWriter, r *http.Request) { a.escolherOutro(); resp(w, true) })
	m.HandleFunc("POST /api/selecao", func(w http.ResponseWriter, r *http.Request) { a.mostrarSelecao(corpo(r)); resp(w, true) })
	m.HandleFunc("POST /api/apagarsave", func(w http.ResponseWriter, r *http.Request) {
		if arq := a.arquivoSave(corpo(r)); arq != "" {
			os.Remove(arq)
			os.Remove(arq + ".png")
		}
		resp(w, a.saves())
	})
	m.HandleFunc("POST /api/painel", func(w http.ResponseWriter, r *http.Request) {
		if err := a.gravarPainel(r); err != nil {
			a.log("painel: %v", err)
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("GET /api/estado", func(w http.ResponseWriter, r *http.Request) { resp(w, a.estado()) })
	m.HandleFunc("GET /api/situacao", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		v := map[string]any{"abertos": a.abertos(), "sair": a.verSair, "erro": a.erro, "capas": a.capasVer, "saves": a.verSaves}
		a.erro = ""
		a.mu.Unlock()
		a.inst.Lock()
		v["instalacao"] = map[string]any{"emu": a.inst.Emu, "ativa": a.inst.Ativa, "etapa": a.inst.Etapa, "feito": a.inst.Feito, "total": a.inst.Total, "erro": a.inst.Erro}
		a.inst.Unlock()
		a.imp.Lock()
		v["importacao"] = Importacao{a.imp.Versao, a.imp.Ocupado, append([]Resultado{}, a.imp.Itens...)}
		a.imp.Unlock()
		resp(w, v)
	})
	reSessao := regexp.MustCompile(`^[a-z0-9]{8,32}$`)
	dirSessao := func(id string) string {
		if !reSessao.MatchString(id) {
			return ""
		}
		return filepath.Join(a.dirReceber(), "u"+id)
	}
	// recebe um arquivo arrastado ou escolhido na janela
	m.HandleFunc("POST /api/receber", func(w http.ResponseWriter, r *http.Request) {
		d, rel := dirSessao(r.URL.Query().Get("s")), caminhoSeguro(r.URL.Query().Get("p"))
		if d == "" || rel == "" {
			falha(w, fmt.Errorf("Arquivo sem nome."))
			return
		}
		p := filepath.Join(d, "orig", rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := gravar(p, r.Body); err != nil {
			os.RemoveAll(d)
			a.log("receber: %v", err)
			falha(w, fmt.Errorf("Não foi possível copiar. Confira o espaço livre no disco."))
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/importar", func(w http.ResponseWriter, r *http.Request) {
		d := dirSessao(corpo(r))
		if _, err := os.Stat(d); d == "" || err != nil {
			falha(w, fmt.Errorf("Nada para adicionar."))
			return
		}
		go a.importar(&sessao{dir: d})
		resp(w, true)
	})
	m.HandleFunc("POST /api/cancelar", func(w http.ResponseWriter, r *http.Request) {
		if d := dirSessao(corpo(r)); d != "" {
			os.RemoveAll(d)
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/capas", func(w http.ResponseWriter, r *http.Request) {
		a.capasMu.Lock()
		a.capasTentadas = map[string]bool{}
		a.capasMu.Unlock()
		resp(w, a.buscarCapas())
	})
	m.HandleFunc("POST /api/limpar", func(w http.ResponseWriter, r *http.Request) { a.limparResultados(); resp(w, true) })
	m.HandleFunc("POST /api/escolher", func(w http.ResponseWriter, r *http.Request) {
		id, sis, _ := strings.Cut(corpo(r), ":")
		if err := a.escolher(id, sis); err != nil {
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/favorito", func(w http.ResponseWriter, r *http.Request) {
		id := corpo(r)
		a.mu.Lock()
		defer a.mu.Unlock()
		if _, ok := a.jogos[id]; !ok {
			falha(w, fmt.Errorf("Jogo não encontrado."))
			return
		}
		if a.dados.Favoritos[id] {
			delete(a.dados.Favoritos, id)
		} else {
			a.dados.Favoritos[id] = true
		}
		a.salvar()
		resp(w, map[string]bool{"favorito": a.dados.Favoritos[id]})
	})
	m.HandleFunc("POST /api/jogar", func(w http.ResponseWriter, r *http.Request) {
		if err := a.jogar(corpo(r)); err != nil {
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/instalar", func(w http.ResponseWriter, r *http.Request) {
		e := acharEmulador(corpo(r))
		a.inst.Lock()
		ocupado := a.inst.Ativa
		if e != nil && !ocupado {
			a.inst.Emu, a.inst.Ativa, a.inst.Erro, a.inst.Etapa = e.ID, true, "", "Preparando"
			go a.instalar(e.ID)
		}
		a.inst.Unlock()
		if e == nil || ocupado {
			falha(w, fmt.Errorf("Já existe uma instalação em andamento."))
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/configurar", func(w http.ResponseWriter, r *http.Request) {
		e := acharEmulador(corpo(r))
		if e == nil || a.caminhoExe(e) == "" {
			falha(w, fmt.Errorf("Instale o emulador primeiro."))
			return
		}
		if err := abrir(a.caminhoExe(e)); err != nil {
			falha(w, err)
			return
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/pagina", func(w http.ResponseWriter, r *http.Request) {
		if e := acharEmulador(corpo(r)); e != nil {
			abrir(e.Pagina)
		}
		resp(w, true)
	})
	m.HandleFunc("POST /api/pasta", func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(a.base, filepath.FromSlash(filepath.Clean("/"+corpo(r))))
		if i, err := os.Stat(p); err != nil || !i.IsDir() {
			falha(w, fmt.Errorf("Pasta não encontrada."))
			return
		}
		abrir(p)
		resp(w, true)
	})
	// só a janela do próprio aplicativo conhece a chave; sites abertos no navegador não.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" || !strings.HasPrefix(r.URL.Path, "/"+a.chave+"/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.StripPrefix("/"+a.chave, m).ServeHTTP(w, r)
	})
}

func (a *App) servir() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go http.Serve(l, a.rotas())
	go a.vigiar(2 * time.Second)
	go a.buscarCapas()
	if os.Getenv("FLIPERAMA_SEM_REDE") == "" {
		go a.instalarTudo()
	}
	return "http://" + l.Addr().String() + "/" + a.chave + "/", nil
}
