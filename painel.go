package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// O painel mostra as teclas e os botões de salvar, voltar e volume em volta do jogo. A tela
// do Fliperama desenha as imagens, porque só ela sabe o tamanho do monitor, e o RetroArch as
// usa como sobreposição.

type painel struct {
	Cfg  string            `json:"cfg"`
	Vp   *[4]int           `json:"vp"` // onde fica a imagem do jogo: x, y, largura, altura
	Imgs map[string]string `json:"imgs"`
	Pad  string            `json:"pad"` // controle conectado: "ps", "xbox" ou vazio
	// medidas do cartão do volume
	Aviso medidasAviso `json:"aviso"`
	// canto do botão "Meus saves", onde a lista abre
	Sel [3]int `json:"sel"`
	// centro e diâmetro da luz do botão "Bot"; altura da barra de botões, que a pausa não escurece
	Luz   [3]int `json:"luz"`
	Barra int    `json:"barra"`
}

var rePainel = regexp.MustCompile(`^[a-z0-9]{1,20}\.png$`)

// dirVaga separa os arquivos de cada jogo aberto: "painel" no primeiro, "painel2" no segundo.
func (a *App) dirVaga(nome string, vaga int) string {
	if vaga > 0 {
		nome += strconv.Itoa(vaga + 1)
	}
	return filepath.Join(a.base, "emuladores", nome)
}

func (a *App) dirPainel(vaga int) string { return a.dirVaga("painel", vaga) }

func (a *App) gravarPainel(r *http.Request) error {
	var p painel
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 40<<20)).Decode(&p); err != nil {
		return err
	}
	a.mu.Lock()
	vaga := a.vagaLivre()
	a.mu.Unlock()
	if vaga >= maxJogos {
		return nil // o aviso de que não cabe outro jogo vem ao abrir
	}
	d := a.dirPainel(vaga)
	os.MkdirAll(d, 0o755)
	for n, v := range p.Imgs {
		if !rePainel.MatchString(n) {
			return errors.New("imagem inválida")
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "data:image/png;base64,"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, n), b, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(d, "painel.cfg"), []byte(p.Cfg), 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	a.painelVp, a.painelPronto, a.aviso, a.pad = p.Vp, true, p.Aviso, p.Pad
	a.selecao = selecao{X: p.Sel[0], Topo: p.Sel[1], Base: p.Sel[2], luz: p.Luz, barra: p.Barra}
	a.mu.Unlock()
	return nil
}

// linhasPainel liga o painel recém-desenhado. Sem ele, o jogo abre do mesmo jeito.
func (a *App) linhasPainel(vaga int) []string {
	if !a.painelPronto {
		return []string{`input_overlay_enable = "false"`}
	}
	a.painelPronto = false
	l := []string{
		`input_overlay_enable = "true"`,
		`input_overlay = "` + filepath.ToSlash(filepath.Join(a.dirPainel(vaga), "painel.cfg")) + `"`,
		`input_overlay_opacity = "1.000000"`,
		`input_overlay_show_mouse_cursor = "true"`,
		`input_overlay_hide_when_gamepad_connected = "false"`,
		`input_overlay_hide_in_menu = "true"`,
		`input_overlay_auto_rotate = "false"`,
		`input_overlay_auto_scale = "false"`,
		`input_overlay_show_inputs = "1"`, // só com ele o botão clicado muda de aparência,
	}
	if v := a.painelVp; v != nil {
		l = append(l, `video_scale_integer = "false"`, `aspect_ratio_index = "23"`,
			fmt.Sprintf(`custom_viewport_x = "%d"`, v[0]), fmt.Sprintf(`custom_viewport_y = "%d"`, v[1]),
			fmt.Sprintf(`custom_viewport_width = "%d"`, v[2]), fmt.Sprintf(`custom_viewport_height = "%d"`, v[3]),
			`video_viewport_bias_x = "0.000000"`, `video_viewport_bias_y = "0.000000"`)
	}
	return l
}

// opcoesNucleo ajusta opções do próprio emulador do videogame, sem tocar nas demais.
func (a *App) opcoesNucleo(dir, sis string) error {
	if sis != "nds" {
		return nil
	}
	// uma tela grande e a outra ao lado; "Trocar telas" inverte as duas
	quer := [][2]string{{"melonds_screen_layout1", "largescreen-top"}, {"melonds_screen_layout2", "largescreen-bottom"},
		{"melonds_number_of_screen_layouts", "2"}, {"melonds_hybrid_ratio", "2"}, {"melonds_show_current_layout", "disabled"},
		// o relógio do jogo segue o do computador; sem isto, voltar um save faz o tempo parar nele
		{"melonds_start_time_mode", "sync"},
		{"melonds_mic_input", "blow"}} // o botão Microfone imita um sopro, sem ocupar o microfone de verdade
	arq := filepath.Join(dir, "config", "melonDS DS", "melonDS DS.opt")
	b, err := os.ReadFile(arq)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var l []string
	for _, x := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		k := strings.TrimSpace(strings.SplitN(x, "=", 2)[0])
		usar := k != ""
		for _, q := range quer {
			usar = usar && k != q[0]
		}
		if usar {
			l = append(l, x)
		}
	}
	for _, q := range quer {
		l = append(l, q[0]+` = "`+q[1]+`"`)
	}
	os.MkdirAll(filepath.Dir(arq), 0o755)
	return os.WriteFile(arq, []byte(strings.Join(l, "\n")+"\n"), 0o644)
}
