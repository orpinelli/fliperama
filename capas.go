package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Capas automáticas: o índice (só nomes) do acervo público de capas do RetroArch vai
// embutido; a imagem é baixada quando o jogo não tem capa. Nunca substitui uma existente.

//go:embed capas.gz
var indiceCapasGz []byte

type capaRef struct{ repo, nome string }

var servidorCapas = "https://raw.githubusercontent.com/libretro-thumbnails/"

func indiceCapas(sis string) (l []capaRef) {
	z, err := gzip.NewReader(bytes.NewReader(indiceCapasGz))
	if err != nil {
		return
	}
	b, _ := io.ReadAll(z)
	dentro, repo := false, ""
	for _, s := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(s, "@"):
			dentro = s[1:] == sis
		case !dentro || s == "":
		case strings.HasPrefix(s, "#") && strings.Contains(s, "_-_"):
			repo = s[1:]
		default:
			l = append(l, capaRef{repo, s})
		}
	}
	return
}

var (
	reGrupo   = regexp.MustCompile(`[\(\[]([^\)\]]*)[\)\]]`)
	palavraNa = map[string]bool{"the": true, "a": true, "an": true, "of": true, "and": true, "e": true, "de": true, "do": true, "da": true, "version": true, "s": true}
	regioes   = map[string]string{"u": "usa", "us": "usa", "usa": "usa", "e": "europe", "eu": "europe", "europe": "europe", "j": "japan", "jp": "japan", "japan": "japan", "b": "brazil", "brazil": "brazil", "w": "world", "world": "world"}
	romanos   = map[string]string{"ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8", "ix": "9", "x": "10"}
)

func palavras(s string) map[string]bool {
	m := map[string]bool{}
	s = strings.ReplaceAll(strings.ReplaceAll(semAcento.Replace(strings.ToLower(s)), "'", ""), "’", "")
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if n := romanos[p]; n != "" {
			p = n
		}
		if !palavraNa[p] {
			m[p] = true
		}
	}
	return m
}

func etiquetas(s string) map[string]bool {
	m := map[string]bool{}
	for _, g := range reGrupo.FindAllStringSubmatch(s, -1) {
		for _, t := range strings.Split(strings.ToLower(g[1]), ",") {
			t = strings.TrimSpace(t)
			if r := regioes[t]; r != "" {
				t = r
			}
			m[t] = true
		}
	}
	return m
}

func ehNumero(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// escolherCapa acha a capa pelo nome do arquivo. Título igual tem preferência; um título
// parecido só vale se contiver todas as palavras do jogo e os mesmos números, para não
// trocar "Mega Man 2" por "Mega Man 3".
func escolherCapa(arquivo string, idx []capaRef) (capaRef, bool) {
	k, titulo := chave(arquivo), nomeBonito(arquivo)
	kt, pj, ej := chave(titulo), palavras(titulo), etiquetas(arquivo)
	melhor, nota := capaRef{}, -1<<30
	for _, c := range idx {
		if chave(c.nome) == k {
			return c, true
		}
		t := nomeBonito(c.nome)
		n := 0
		if chave(t) != kt {
			pc := palavras(t)
			if len(pj) < 2 || len(pc) < len(pj) || len(pc)-len(pj) > 3 {
				continue
			}
			ok := true
			for p := range pj {
				ok = ok && pc[p]
			}
			for p := range pc {
				ok = ok && (pj[p] || !ehNumero(p))
			}
			if !ok {
				continue
			}
			n -= 100 * (1 + len(pc) - len(pj))
		}
		ec := etiquetas(c.nome)
		temRegiao := false
		for _, r := range []string{"usa", "europe", "japan", "brazil", "world"} {
			if ej[r] {
				temRegiao = true
				if ec[r] {
					n += 40
				}
			}
		}
		if !temRegiao {
			switch {
			case ec["usa"], ec["world"]:
				n += 30
			case ec["europe"]:
				n += 20
			}
		}
		for e := range ec {
			if !ej[e] {
				n-- // edição mais simples primeiro
				for _, ruim := range []string{"beta", "proto", "demo", "debug", "sample", "hack", "pirate", "gamecube", "virtual console", "video"} {
					if strings.Contains(e, ruim) {
						n -= 25
					}
				}
			}
		}
		if n > nota {
			melhor, nota = c, n
		}
	}
	return melhor, nota > -1<<30
}

func baixarCapa(c capaRef) ([]byte, error) {
	for i := 0; i < 4; i++ {
		r, err := cliente.Get(servidorCapas + c.repo + "/Named_Boxarts/" + url.PathEscape(c.nome+".png"))
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 12<<20))
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if r.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("o acervo respondeu %d", r.StatusCode)
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
			return b, nil
		}
		// no acervo, capas repetidas são só o nome de outra capa
		s := strings.TrimSpace(string(b[:min(len(b), 400)]))
		if len(b) > 400 || !strings.HasSuffix(s, ".png") || strings.Contains(s, "/") {
			break
		}
		c.nome = strings.TrimSuffix(s, ".png")
	}
	return nil, fmt.Errorf("a imagem não é válida")
}

// buscarCapas baixa as capas que faltam. Cada jogo é tentado uma vez por abertura.
func (a *App) buscarCapas() (achadas int) {
	if os.Getenv("FLIPERAMA_SEM_REDE") != "" {
		return
	}
	a.capasMu.Lock()
	defer a.capasMu.Unlock()
	raiz := filepath.Join(a.base, "jogos")
	for _, s := range a.cat.Sistemas {
		var idx []capaRef
		pasta := filepath.Join(a.base, "imagens", "capas", s.ID)
		tem := indiceImagens(pasta)
		for _, j := range varrer(raiz, s) {
			if tem[chave(j.Capa)] != "" || tem[chave(j.Nome)] != "" || a.capasTentadas[j.ID] {
				continue
			}
			a.capasTentadas[j.ID] = true
			if idx == nil {
				if idx = indiceCapas(s.ID); len(idx) == 0 {
					break
				}
			}
			c, ok := escolherCapa(j.Capa, idx)
			if !ok {
				a.log("capa não encontrada: %s", j.Capa)
				continue
			}
			b, err := baixarCapa(c)
			if err != nil {
				a.log("capa %s: %v", j.Capa, err)
				delete(a.capasTentadas, j.ID)
				continue
			}
			os.MkdirAll(pasta, 0o755)
			if err := os.WriteFile(filepath.Join(pasta, j.Capa+".png"), b, 0o644); err != nil {
				a.log("capa %s: %v", j.Capa, err)
				continue
			}
			a.log("capa: %s <- %s", j.Capa, c.nome)
			achadas++
			a.mu.Lock()
			a.capasVer++
			a.mu.Unlock()
		}
	}
	return
}
