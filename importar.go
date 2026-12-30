package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	pastaNovos = "novos jogos"
	pastaFeito = "_ja adicionados"
	pastaRuim  = "_nao reconhecidos"
)

type Resultado struct {
	ID      string   `json:"id"`
	Nome    string   `json:"nome"`
	Sistema string   `json:"sistema"`
	Jogo    string   `json:"jogo"`
	Estado  string   `json:"estado"` // ok, repetido, erro, escolher, bios
	Msg     string   `json:"msg"`
	Opcoes  []string `json:"opcoes"`
}

type Importacao struct {
	Versao  int         `json:"versao"`
	Ocupado bool        `json:"ocupado"`
	Itens   []Resultado `json:"itens"`
}

type unidade struct {
	nome   string
	arqs   []string // o primeiro é o que o emulador abre
	pasta  string   // jogo em pasta (PS3)
	origem string   // item de primeiro nível de onde veio
	id     Ident
}

type sessao struct {
	dir     string
	entrada bool // veio da pasta "novos jogos"
	pend    map[string]unidade
	ruim    map[string]bool
	bom     map[string]bool
}

func (a *App) dirReceber() string { return filepath.Join(a.base, ".recebendo") }

// restaurarSessoes devolve à pasta de entrada o que ficou no meio do caminho e limpa cópias.
func (a *App) restaurarSessoes() {
	ds, _ := os.ReadDir(a.dirReceber())
	for _, d := range ds {
		p := filepath.Join(a.dirReceber(), d.Name())
		if strings.HasPrefix(d.Name(), "e") {
			its, _ := os.ReadDir(filepath.Join(p, "orig"))
			ok := true
			for _, it := range its {
				if err := mover(filepath.Join(p, "orig", it.Name()), nomeLivre(filepath.Join(a.base, pastaNovos, it.Name()))); err != nil {
					ok = false
				}
			}
			if !ok {
				continue
			}
		}
		os.RemoveAll(p)
	}
}

func mover(de, para string) error {
	if err := os.MkdirAll(filepath.Dir(para), 0o755); err != nil {
		return err
	}
	return os.Rename(de, para) // tudo fica dentro da pasta do Fliperama, no mesmo disco
}

func nomeLivre(p string) string {
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	ext := filepath.Ext(p)
	if i, e := os.Stat(p); e == nil && i.IsDir() {
		ext = ""
	}
	b := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		q := fmt.Sprintf("%s (%d)%s", b, i, ext)
		if _, err := os.Lstat(q); err != nil {
			return q
		}
	}
}

var reProibido = regexp.MustCompile(`[<>:"|?*\x00-\x1f]`)
var reReservado = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

// caminhoSeguro limpa um caminho vindo de fora; nunca sai da pasta de destino.
func caminhoSeguro(rel string) string {
	var out []string
	for _, s := range strings.Split(strings.ReplaceAll(rel, `\`, "/"), "/") {
		s = strings.TrimRight(strings.TrimSpace(reProibido.ReplaceAllString(s, "_")), ". ")
		if s == "" {
			continue
		}
		if reReservado.MatchString(s) {
			s = "_" + s
		}
		out = append(out, s)
	}
	return filepath.Join(out...)
}

func ehCompactado(p string) bool {
	return tipoCompactado(p) != ""
}

// tipoCompactado olha o começo do arquivo: muito 7z circula com o nome ".zip".
func tipoCompactado(p string) string {
	switch extDe(p) {
	case "zip", "7z", "rar", "001":
	default:
		return ""
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 6)
	io.ReadFull(f, b)
	switch {
	case string(b[:2]) == "PK":
		return "zip"
	case string(b) == "7z\xbc\xaf\x27\x1c":
		return "7z"
	case string(b[:4]) == "Rar!":
		return "rar"
	}
	return "zip" // estragado: a abertura avisa
}

func descompactarZip(arq, dest string) error {
	z, err := zip.OpenReader(arq)
	if err != nil {
		return errors.New("o arquivo compactado está danificado")
	}
	defer z.Close()
	for _, f := range z.File {
		rel := caminhoSeguro(f.Name)
		if rel == "" || f.FileInfo().IsDir() || !f.Mode().IsRegular() {
			continue
		}
		if f.Flags&1 != 0 {
			return errors.New("o arquivo compactado tem senha. Extraia antes de adicionar")
		}
		p := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return errors.New("o arquivo compactado usa um formato que não consigo abrir. Extraia antes de adicionar")
		}
		err = gravar(p, r)
		r.Close()
		if err != nil {
			return fmt.Errorf("não foi possível extrair: %v", err)
		}
	}
	return nil
}

func gravar(p string, r io.Reader) error {
	w, err := os.Create(p)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if e := w.Close(); err == nil {
		err = e
	}
	return err
}

func listarArquivos(raiz string) (l []string) {
	filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			l = append(l, p)
		}
		return nil
	})
	return
}

// importar examina uma sessão inteira: abre os compactados, monta os jogos e guarda cada um.
func (a *App) importar(s *sessao) {
	a.impMu.Lock()
	defer a.impMu.Unlock()
	a.setOcupado(true)
	defer a.setOcupado(false)
	s.pend, s.ruim, s.bom = map[string]unidade{}, map[string]bool{}, map[string]bool{}
	orig, ext := filepath.Join(s.dir, "orig"), filepath.Join(s.dir, "ext")

	type raiz struct {
		dir, origem string
		nivel       int
	}
	var raizes []raiz
	itens, _ := os.ReadDir(orig)
	origemDe := func(r raiz, p string) string {
		if r.origem != "" {
			return r.origem
		}
		rel, _ := filepath.Rel(r.dir, p)
		return strings.Split(filepath.ToSlash(rel), "/")[0]
	}
	fila := []raiz{{orig, "", 0}}
	nx := 0
	for len(fila) > 0 {
		r := fila[0]
		fila = fila[1:]
		raizes = append(raizes, r)
		for _, p := range listarArquivos(r.dir) {
			if !ehCompactado(p) || r.nivel >= 2 {
				continue
			}
			nx++
			base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			dest := filepath.Join(ext, strconv.Itoa(nx), caminhoSeguro(base))
			os.MkdirAll(dest, 0o755)
			var err error
			if tipoCompactado(p) == "zip" {
				err = descompactarZip(p, dest)
			} else if e := a.extrair(p, dest); e != nil {
				err = errors.New("não consegui abrir este " + strings.ToUpper(tipoCompactado(p)) + ". Extraia antes de adicionar")
			}
			o := origemDe(r, p)
			if err != nil {
				s.ruim[o] = true
				a.addResultado(Resultado{Nome: filepath.Base(p), Estado: "erro", Msg: err.Error()})
				continue
			}
			fila = append(fila, raiz{dest, o, r.nivel + 1})
		}
	}
	achou := map[string]bool{}
	for _, r := range raizes {
		for _, u := range montar(r.dir) {
			// atalho de jogo de PC: só o que o usuário pôs solto na pasta de entrada, nunca de dentro de um ZIP
			if e := extDe(u.arqs[0]); (e == "lnk" || e == "url") && s.entrada && r.nivel == 0 && filepath.Dir(u.arqs[0]) == orig {
				u.id = Ident{Sis: "pc"}
			}
			ref := u.pasta
			if ref == "" {
				ref = u.arqs[0]
			}
			u.origem = origemDe(r, ref)
			if u.origem == "." {
				u.origem = ""
			}
			achou[u.origem] = true
			for _, p := range u.arqs {
				achou[origemDe(r, p)] = true
			}
			a.guardar(s, u)
		}
	}
	for _, it := range itens {
		if !achou[it.Name()] && !s.ruim[it.Name()] {
			s.ruim[it.Name()] = true
			if len(achou) > 0 && !it.IsDir() && !ehCompactado(it.Name()) {
				continue // foto ou texto solto ao lado dos jogos: não precisa de aviso
			}
			a.addResultado(Resultado{Nome: it.Name(), Estado: "erro", Msg: "Não encontrei nenhum jogo aqui."})
		}
	}
	a.agruparDiscos()
	a.encerrar(s)
	go a.buscarCapas()
}

// montar junta os arquivos que formam cada jogo (.cue com .bin, pasta de PS3 etc.).
func montar(raiz string) (us []unidade) {
	usado := map[string]bool{}
	marca := func(p string) { usado[strings.ToLower(p)] = true }
	arqs := listarArquivos(raiz)
	porNome := map[string]string{}
	for _, p := range arqs {
		porNome[strings.ToLower(p)] = p
	}
	base := func(p string) string { return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) }
	// pastas de PS3
	for _, p := range arqs {
		if !strings.EqualFold(filepath.Base(p), "EBOOT.BIN") || !strings.EqualFold(filepath.Base(filepath.Dir(p)), "USRDIR") {
			continue
		}
		g := filepath.Dir(filepath.Dir(p))
		if strings.EqualFold(filepath.Base(g), "PS3_GAME") {
			if g == raiz {
				us = append(us, unidade{nome: "PS3_GAME", arqs: []string{p}, id: Ident{Erro: "está incompleto. Envie a pasta que contém PS3_GAME"}})
				continue
			}
			g = filepath.Dir(g)
		}
		nome := filepath.Base(g)
		if g == raiz && filepath.Base(raiz) == "orig" {
			us = append(us, unidade{nome: "PS3_GAME", arqs: []string{p}, id: Ident{Erro: "está sem o nome do jogo. Envie a pasta que contém PS3_GAME"}})
			for _, q := range arqs {
				if strings.HasPrefix(q, g+string(os.PathSeparator)) {
					marca(q)
				}
			}
			continue
		}
		us = append(us, unidade{nome: nome, pasta: g, arqs: []string{p}, id: Ident{Sis: "ps3"}})
		for _, q := range arqs {
			if strings.HasPrefix(q, g+string(os.PathSeparator)) {
				marca(q)
			}
		}
	}
	irmao := func(p, ext string) string {
		return porNome[strings.ToLower(strings.TrimSuffix(p, filepath.Ext(p))+"."+ext)]
	}
	for _, tipo := range []string{"cue", "ccd"} {
		for _, p := range arqs {
			if extDe(p) != tipo || usado[strings.ToLower(p)] {
				continue
			}
			u := unidade{nome: base(p), arqs: []string{p}}
			marca(p)
			falta := ""
			if tipo == "cue" {
				b, _ := os.ReadFile(p)
				for _, m := range reCueFile.FindAllStringSubmatch(string(b), -1) {
					n := m[1] + m[2]
					q := porNome[strings.ToLower(filepath.Join(filepath.Dir(p), filepath.Base(strings.ReplaceAll(n, `\`, "/"))))]
					if q == "" {
						falta = n
						continue
					}
					if !usado[strings.ToLower(q)] {
						u.arqs = append(u.arqs, q)
						marca(q)
					}
				}
			} else if q := irmao(p, "img"); q != "" {
				u.arqs = append(u.arqs, q)
				marca(q)
			} else {
				falta = base(p) + ".img"
			}
			for _, e := range []string{"sub", "sbi"} {
				if q := irmao(p, e); q != "" {
					u.arqs = append(u.arqs, q)
					marca(q)
				}
			}
			switch {
			case falta != "":
				u.id = Ident{Erro: "está incompleto: falta o arquivo " + falta}
			case len(u.arqs) < 2:
				u.id = Ident{Erro: "está incompleto: falta o arquivo .bin"}
			default:
				u.id = identificar(u.arqs[1])
				if u.id.Sis == "" && u.id.Erro == "" {
					u.id = Ident{Opcoes: []string{"ps1", "ps2", "saturn", "pce"}}
				}
			}
			us = append(us, u)
		}
	}
	for _, p := range arqs {
		if usado[strings.ToLower(p)] || ehCompactado(p) || extDe(p) == "m3u" {
			continue
		}
		if id := identificar(p); !id.Nada {
			us = append(us, unidade{nome: base(p), arqs: []string{p}, id: id})
		}
	}
	return
}

func (a *App) guardar(s *sessao, u unidade) {
	r := Resultado{Nome: nomeBonito(u.nome), Sistema: u.id.Sis}
	switch {
	case u.id.Erro != "":
		s.ruim[u.origem] = true
		r.Nome, r.Estado, r.Msg = filepath.Base(u.arqs[0]), "erro", "Este arquivo "+u.id.Erro+"."
	case len(u.id.Opcoes) > 0:
		a.impSeq++
		r.ID, r.Estado, r.Opcoes = fmt.Sprintf("p%d", a.impSeq), "escolher", u.id.Opcoes
		s.pend[r.ID] = u
		a.mu.Lock()
		a.pendentes[r.ID] = s
		a.mu.Unlock()
	case u.id.Sis == "bios":
		dest := filepath.Join(a.base, "bios", strings.ToLower(caminhoSeguro(filepath.Base(u.arqs[0]))))
		if u.id.Destino != "" {
			dest = filepath.Join(a.base, "bios", filepath.FromSlash(u.id.Destino))
		}
		if err := mover(u.arqs[0], nomeLivre(dest)); err != nil {
			r.Estado, r.Msg = "erro", "Não foi possível guardar: "+err.Error()
			s.ruim[u.origem] = true
			break
		}
		r.Nome, r.Sistema, r.Estado, r.Msg = filepath.Base(u.arqs[0]), "", "bios", u.id.Msg
		s.bom[u.origem] = true
	default:
		id, repetido, err := a.instalarJogo(u)
		r.Jogo = id
		if err != nil {
			r.Estado, r.Msg = "erro", "Não foi possível guardar: "+err.Error()
			s.ruim[u.origem] = true
			break
		}
		r.Estado = "ok"
		if repetido {
			r.Estado, r.Msg = "repetido", "Já estava na sua lista."
		}
		s.bom[u.origem] = true
	}
	a.log("importar %s: %s %s %s", u.nome, r.Estado, r.Sistema, r.Msg)
	a.addResultado(r)
}

func tamanhoPrincipal(p string) int64 {
	if e := extDe(p); e == "cue" {
		b, _ := os.ReadFile(p)
		if m := reCueFile.FindStringSubmatch(string(b)); m != nil {
			p = filepath.Join(filepath.Dir(p), m[1]+m[2])
		}
	} else if e == "ccd" {
		p = strings.TrimSuffix(p, filepath.Ext(p)) + ".img"
	}
	if i, err := os.Stat(p); err == nil {
		return i.Size()
	}
	return -1
}

func (a *App) instalarJogo(u unidade) (id string, repetido bool, err error) {
	sis, ok := a.sistema(u.id.Sis)
	if !ok {
		return "", false, errors.New("videogame desconhecido")
	}
	raiz := filepath.Join(a.base, "jogos", sis.ID)
	arqs := u.arqs
	if sis.ID == "ps2" && len(arqs) > 1 {
		arqs = arqs[1:2] // o PCSX2 abre o .bin diretamente
	}
	nome := caminhoSeguro(strings.NewReplacer("/", "_", `\`, "_").Replace(u.nome))
	if nome == "" {
		nome = "Jogo"
	}
	aceita := false
	ext := extDe(arqs[0])
	for _, e := range sis.Ext {
		aceita = aceita || e == ext
	}
	if !aceita {
		ext = sis.Ext[0]
	}
	tam := tamanhoPrincipal(arqs[0])
	for _, j := range varrerTudo(filepath.Join(a.base, "jogos"), sis) {
		if chave(j.Capa) == chave(nome) && (u.pasta != "" || tamanhoPrincipal(j.caminho) == tam) {
			return j.ID, true, nil
		}
	}
	rel := func(p string) string { r, _ := filepath.Rel(raiz, p); return sis.ID + "/" + filepath.ToSlash(r) }
	if u.pasta != "" {
		d := nomeLivre(filepath.Join(raiz, nome))
		if err = mover(u.pasta, d); err != nil {
			return
		}
		r, _ := filepath.Rel(u.pasta, arqs[0])
		return rel(filepath.Join(d, r)), false, nil
	}
	gerarCue := (sis.ID == "ps1" || sis.ID == "saturn") && len(arqs) == 1 && u.id.Cru
	if len(arqs) == 1 && !gerarCue {
		d := nomeLivre(filepath.Join(raiz, nome+"."+ext))
		return rel(d), false, mover(arqs[0], d)
	}
	d := nomeLivre(filepath.Join(raiz, nome))
	for i := len(arqs) - 1; i >= 0; i-- { // o principal por último
		if err = mover(arqs[i], filepath.Join(d, filepath.Base(arqs[i]))); err != nil {
			return
		}
	}
	princ := filepath.Join(d, filepath.Base(arqs[0]))
	if gerarCue {
		cue := filepath.Join(d, nome+".cue")
		modo := "MODE2"
		if sis.ID == "saturn" {
			modo = "MODE1"
		}
		txt := fmt.Sprintf("FILE \"%s\" BINARY\r\n  TRACK 01 %s/2352\r\n    INDEX 01 00:00:00\r\n", filepath.Base(arqs[0]), modo)
		if err = os.WriteFile(cue, []byte(txt), 0o644); err != nil {
			return
		}
		princ = cue
	}
	return rel(princ), false, nil
}

var reDisco = regexp.MustCompile(`(?i)[\s_-]*[\(\[]?\b(?:disc|disk|cd|disco)[\s_-]*(\d)\b[^\)\]]*[\)\]]?`)

// agruparDiscos transforma "Jogo (Disc 1)", "(Disc 2)" do PS1 em um item só, com .m3u.
func (a *App) agruparDiscos() {
	a.agrupar("ps1")
	a.agrupar("saturn")
}

func (a *App) agrupar(sis string) {
	s, ok := a.sistema(sis)
	if !ok {
		return
	}
	raiz := filepath.Join(a.base, "jogos", sis)
	type disco struct {
		n   string
		rel string
	}
	grupos, nomes := map[string][]disco{}, map[string]string{}
	for _, j := range varrer(filepath.Join(a.base, "jogos"), s) {
		m := reDisco.FindStringSubmatchIndex(j.Capa)
		if m == nil || extDe(j.caminho) == "m3u" {
			continue
		}
		nome := strings.TrimSpace(j.Capa[:m[0]] + j.Capa[m[1]:])
		k := chave(nome)
		if k == "" {
			continue
		}
		r, _ := filepath.Rel(raiz, j.caminho)
		grupos[k] = append(grupos[k], disco{j.Capa[m[2]:m[3]], filepath.ToSlash(r)})
		if nomes[k] == "" {
			nomes[k] = nome
		}
	}
	for k, g := range grupos {
		p := filepath.Join(raiz, nomes[k]+".m3u")
		velho, _ := os.ReadFile(p)
		if len(g) < 2 && len(velho) == 0 {
			continue
		}
		for _, l := range strings.Split(string(velho), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				n := ""
				if m := reDisco.FindStringSubmatch(filepath.Base(l)); m != nil {
					n = m[1]
				}
				g = append(g, disco{n, l})
			}
		}
		sort.SliceStable(g, func(i, j int) bool { return g[i].n < g[j].n })
		var b strings.Builder
		visto := map[string]bool{}
		for _, d := range g {
			if !visto[d.rel] {
				visto[d.rel] = true
				b.WriteString(d.rel + "\n")
			}
		}
		os.WriteFile(p, []byte(b.String()), 0o644)
	}
}

// encerrar arruma a sessão quando não há mais escolhas pendentes. Nada que veio da
// pasta "novos jogos" é apagado: sobras vão para as subpastas de conferência.
func (a *App) encerrar(s *sessao) {
	if len(s.pend) > 0 {
		return
	}
	if s.entrada {
		its, _ := os.ReadDir(filepath.Join(s.dir, "orig"))
		for _, it := range its {
			p := filepath.Join(s.dir, "orig", it.Name())
			if it.IsDir() && len(listarArquivos(p)) == 0 {
				continue
			}
			sub := pastaFeito
			if s.ruim[it.Name()] || !s.bom[it.Name()] {
				sub = pastaRuim
			}
			if err := mover(p, nomeLivre(filepath.Join(a.base, pastaNovos, sub, it.Name()))); err != nil {
				a.log("sobra %s: %v", it.Name(), err)
				return // mantém a sessão; volta para a entrada na próxima abertura
			}
		}
	}
	os.RemoveAll(s.dir)
}

// escolher resolve uma dúvida. sistema vazio = desistir.
func (a *App) escolher(id, sistema string) error {
	a.impMu.Lock()
	defer a.impMu.Unlock()
	a.mu.Lock()
	s := a.pendentes[id]
	delete(a.pendentes, id)
	a.mu.Unlock()
	if s == nil {
		return errors.New("Este item já foi resolvido.")
	}
	u := s.pend[id]
	valido := sistema == ""
	for _, o := range u.id.Opcoes {
		valido = valido || o == sistema
	}
	if !valido {
		a.mu.Lock()
		a.pendentes[id] = s
		a.mu.Unlock()
		return errors.New("Escolha um videogame da lista.")
	}
	delete(s.pend, id)
	a.imp.Lock()
	for i, r := range a.imp.Itens {
		if r.ID == id {
			a.imp.Itens = append(a.imp.Itens[:i:i], a.imp.Itens[i+1:]...)
			break
		}
	}
	a.imp.Versao++
	a.imp.Unlock()
	if sistema != "" {
		u.id = Ident{Sis: sistema, Cru: u.id.Cru}
		a.guardar(s, u)
		a.agruparDiscos()
		go a.buscarCapas()
	} else {
		s.ruim[u.origem] = true
	}
	a.encerrar(s)
	return nil
}

func (a *App) setOcupado(v bool) { a.imp.Lock(); a.imp.Ocupado = v; a.imp.Versao++; a.imp.Unlock() }

func (a *App) addResultado(r Resultado) {
	a.imp.Lock()
	a.imp.Itens = append([]Resultado{r}, a.imp.Itens...)
	a.imp.Versao++
	a.imp.Unlock()
}

// limparResultados tira da tela o que já foi resolvido.
func (a *App) limparResultados() {
	a.imp.Lock()
	var l []Resultado
	for _, r := range a.imp.Itens {
		if r.Estado == "escolher" {
			l = append(l, r)
		}
	}
	a.imp.Itens = l
	a.imp.Versao++
	a.imp.Unlock()
}

// vigiar importa sozinho o que aparecer na pasta "novos jogos", depois que a cópia terminar.
func (a *App) vigiar(espera time.Duration) {
	antes := ""
	for ; ; time.Sleep(espera) {
		foto, nomes := a.fotoNovos()
		if foto == "" || foto != antes {
			antes = foto
			continue
		}
		antes = ""
		dir := filepath.Join(a.dirReceber(), fmt.Sprintf("e%d", time.Now().UnixNano()))
		var movidos []string
		falhou := false
		for _, n := range nomes {
			// no Windows, renomear falha enquanto outro programa ainda grava o arquivo
			if err := mover(filepath.Join(a.base, pastaNovos, n), filepath.Join(dir, "orig", n)); err != nil {
				falhou = true
				break
			}
			movidos = append(movidos, n)
		}
		if falhou {
			for _, n := range movidos {
				mover(filepath.Join(dir, "orig", n), filepath.Join(a.base, pastaNovos, n))
			}
			if its, _ := os.ReadDir(filepath.Join(dir, "orig")); len(its) == 0 {
				os.RemoveAll(dir)
			}
			continue
		}
		a.importar(&sessao{dir: dir, entrada: true})
	}
}

func (a *App) fotoNovos() (string, []string) {
	its, _ := os.ReadDir(filepath.Join(a.base, pastaNovos))
	var b strings.Builder
	var nomes []string
	for _, it := range its {
		n := it.Name()
		if strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".") || strings.EqualFold(n, "desktop.ini") || strings.EqualFold(n, "Thumbs.db") {
			continue
		}
		switch extDe(n) {
		case "crdownload", "part", "tmp", "partial", "download":
			continue // download ainda em andamento
		}
		nomes = append(nomes, n)
		filepath.WalkDir(filepath.Join(a.base, pastaNovos, n), func(p string, d os.DirEntry, err error) error {
			if err == nil {
				if i, e := d.Info(); e == nil {
					fmt.Fprintf(&b, "%s|%d|%d\n", p, i.Size(), i.ModTime().UnixNano())
				}
			}
			return nil
		})
	}
	return b.String(), nomes
}
