package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type Empresa struct {
	ID   string `json:"id"`
	Nome string `json:"nome"`
	Cor  string `json:"cor"`
	Logo string `json:"logo"`
}

type Sistema struct {
	ID       string   `json:"id"`
	Empresa  string   `json:"empresa"`
	Nome     string   `json:"nome"`
	Curto    string   `json:"curto"`
	Ext      []string `json:"ext"`
	Emulador string   `json:"emulador"`
	Nucleo   string   `json:"nucleo"`
	Logo     string   `json:"logo"`
	Controle Controle `json:"controle"`
}

type Catalogo struct {
	Empresas []Empresa `json:"empresas"`
	Sistemas []Sistema `json:"sistemas"`
}

type Jogo struct {
	ID       string `json:"id"` // sistema/caminho relativo, com barras normais
	Nome     string `json:"nome"`
	Sistema  string `json:"sistema"`
	Capa     string `json:"capa"`
	Favorito bool   `json:"favorito"`
	Ultima   int64  `json:"ultima"`
	Minutos  int64  `json:"minutos"`
	caminho  string // o que o emulador abre
}

var (
	reTags    = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)
	reEspacos = regexp.MustCompile(`\s+`)
	reCueFile = regexp.MustCompile(`(?im)^\s*FILE\s+(?:"([^"]+)"|(\S+))`)
	extImagem = []string{".png", ".jpg", ".jpeg", ".webp", ".gif"}
)

// nomeBonito tira "(USA)", "[!]" e sublinhados do nome do arquivo.
func nomeBonito(base string) string {
	n := strings.ReplaceAll(base, "_", " ")
	limpo := strings.TrimSpace(reEspacos.ReplaceAllString(reTags.ReplaceAllString(n, ""), " "))
	if limpo == "" {
		return strings.TrimSpace(n)
	}
	// "Zelda, The" -> "The Zelda"
	for _, a := range []string{"The", "A", "An"} {
		if s, ok := strings.CutSuffix(limpo, ", "+a); ok {
			return a + " " + s
		}
		if i := strings.Index(limpo, ", "+a+" - "); i > 0 {
			return a + " " + limpo[:i] + limpo[i+len(a)+2:]
		}
	}
	return limpo
}

var semAcento = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "ê", "e", "è", "e", "ë", "e",
	"í", "i", "î", "i", "ï", "i", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ú", "u", "ü", "u", "û", "u", "ç", "c", "ñ", "n")

// chave permite achar a capa mesmo com diferença de maiúsculas, acentos e pontuação.
func chave(s string) string {
	var b strings.Builder
	for _, r := range semAcento.Replace(strings.ToLower(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func indiceImagens(pasta string) map[string]string {
	m := map[string]string{}
	itens, _ := os.ReadDir(pasta)
	for _, it := range itens {
		ext := strings.ToLower(filepath.Ext(it.Name()))
		for _, e := range extImagem {
			if ext == e && !it.IsDir() {
				m[chave(strings.TrimSuffix(it.Name(), filepath.Ext(it.Name())))] = it.Name()
			}
		}
	}
	return m
}

// varrer lista os jogos de uma pasta. Regras: um .cue esconde os .bin que ele cita;
// um .m3u esconde os discos que ele lista; no PS3, uma pasta com EBOOT.BIN é um jogo.
func varrer(raiz string, s Sistema) []Jogo { return listarJogos(raiz, s, false) }

// varrerTudo inclui também os discos escondidos por um .m3u.
func varrerTudo(raiz string, s Sistema) []Jogo { return listarJogos(raiz, s, true) }

func listarJogos(raiz string, s Sistema, tudo bool) []Jogo {
	pasta := filepath.Join(raiz, s.ID)
	aceita := map[string]int{}
	for i, e := range s.Ext {
		aceita["."+e] = i
	}
	type item struct{ caminho, nome string }
	var itens []item
	oculto := map[string]bool{}
	marca := func(p string) { oculto[strings.ToLower(filepath.Clean(p))] = true }
	filepath.WalkDir(pasta, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != pasta && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if s.ID == "ps3" && p != pasta {
				for _, sub := range []string{"PS3_GAME/USRDIR/EBOOT.BIN", "USRDIR/EBOOT.BIN"} {
					eb := filepath.Join(p, filepath.FromSlash(sub))
					if _, e := os.Stat(eb); e == nil {
						itens = append(itens, item{eb, d.Name()})
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if _, ok := aceita[ext]; !ok {
			return nil
		}
		itens = append(itens, item{p, strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))})
		if ext == ".ccd" {
			marca(strings.TrimSuffix(p, filepath.Ext(p)) + ".img")
		}
		if ext == ".cue" || ext == ".m3u" && !tudo {
			b, _ := os.ReadFile(p)
			dir := filepath.Dir(p)
			if ext == ".cue" {
				for _, m := range reCueFile.FindAllStringSubmatch(string(b), -1) {
					marca(filepath.Join(dir, m[1]+m[2]))
				}
			} else {
				for _, l := range strings.Split(string(b), "\n") {
					if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
						marca(filepath.Join(dir, filepath.FromSlash(l)))
					}
				}
			}
		}
		return nil
	})
	var jogos []Jogo
	for _, it := range itens {
		if oculto[strings.ToLower(filepath.Clean(it.caminho))] {
			continue
		}
		rel, err := filepath.Rel(pasta, it.caminho)
		if err != nil {
			continue
		}
		jogos = append(jogos, Jogo{ID: s.ID + "/" + filepath.ToSlash(rel), Nome: nomeBonito(it.nome), Sistema: s.ID, caminho: it.caminho,
			Capa: it.nome})
	}
	sort.SliceStable(jogos, func(i, j int) bool { return chave(jogos[i].Nome) < chave(jogos[j].Nome) })
	return jogos
}
