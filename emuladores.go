package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Emulador struct {
	ID      string `json:"id"`
	Nome    string `json:"nome"`
	Para    string `json:"para"`
	Pagina  string `json:"pagina"`
	Precisa string `json:"precisa"`
	Pronto  bool   `json:"pronto"`
	Parcial bool   `json:"parcial"`
	Erro    string `json:"erro"`
	exe     string
}

var emuladores = []Emulador{
	{ID: "retroarch", Nome: "RetroArch", Para: "todos os videogames, menos PS2 e PS3", Pagina: "https://www.retroarch.com/?page=platforms", exe: "retroarch.exe",
		Precisa: "Na maioria, só dos jogos. Saturn, Xbox e PS Vita pedem BIOS ou sistema do console."},
	{ID: "pcsx2", Nome: "PCSX2", Para: "PlayStation 2", Pagina: "https://pcsx2.net/downloads/", exe: "pcsx2-qt.exe",
		Precisa: "BIOS extraída do seu PlayStation 2. Adicione-a como se fosse um jogo, e ela vai para a pasta certa."},
	{ID: "rpcs3", Nome: "RPCS3", Para: "PlayStation 3", Pagina: "https://rpcs3.net/download", exe: "rpcs3.exe",
		Precisa: "Atualização oficial do PS3 (PS3UPDAT.PUP), gratuita no site da Sony. Em Configurar, use File > Install Firmware."},
}

const (
	retroarchURL  = "https://buildbot.libretro.com/stable/1.22.2/windows/x86_64/RetroArch.7z"
	nucleosURL    = "https://buildbot.libretro.com/nightly/windows/x86_64/latest/%s_libretro.dll.zip"
	autoconfigURL = "https://buildbot.libretro.com/assets/frontend/autoconfig.zip"
	dolphinURL    = "https://buildbot.libretro.com/assets/system/Dolphin.zip"
	ppssppURL     = "https://buildbot.libretro.com/assets/system/PPSSPP.zip"
	seteZURL      = "https://www.7-zip.org/a/7zr.exe"
)

var reserva = map[string]string{
	"pcsx2": "https://github.com/PCSX2/pcsx2/releases/download/v2.8.2/pcsx2-v2.8.2-windows-x64-Qt.7z",
	"rpcs3": "https://github.com/RPCS3/rpcs3-binaries-win/releases/download/build-ee50b804ac62483b452daa1e6df80ffed1e72c99/rpcs3-v0.0.44-20691-ee50b804_win64_msvc.7z",
}

func acharEmulador(id string) *Emulador {
	for i := range emuladores {
		if emuladores[i].ID == id {
			return &emuladores[i]
		}
	}
	return nil
}

// caminhoExe procura o programa na pasta do emulador (em qualquer subpasta).
func (a *App) caminhoExe(e *Emulador) string {
	raiz := filepath.Join(a.base, "emuladores", e.ID)
	achado := ""
	filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && strings.Count(strings.TrimPrefix(p, raiz), string(os.PathSeparator)) > 2 {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(d.Name(), e.exe) {
			achado = p
			return filepath.SkipAll
		}
		return nil
	})
	return achado
}

// ---- instalação ----

type Instalacao struct {
	sync.Mutex
	Emu    string `json:"emu"`
	Ativa  bool   `json:"ativa"`
	Etapa  string `json:"etapa"`
	Feito  int64  `json:"feito"`
	Total  int64  `json:"total"`
	Erro   string `json:"erro"`
	Pagina string `json:"pagina"`
}

func (i *Instalacao) etapa(s string) {
	i.Lock()
	i.Etapa, i.Feito, i.Total = s, 0, 0
	i.Unlock()
}

var cliente = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 40 * time.Second}}

func (a *App) baixar(url, destino string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("endereço sem https")
	}
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "Fliperama/1.0")
	r, err := cliente.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("o site respondeu %d", r.StatusCode)
	}
	a.inst.Lock()
	a.inst.Total = r.ContentLength
	a.inst.Unlock()
	f, err := os.Create(destino)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	var n int64
	for {
		k, e := r.Body.Read(buf)
		if k > 0 {
			if _, w := f.Write(buf[:k]); w != nil {
				return w
			}
			n += int64(k)
			a.inst.Lock()
			a.inst.Feito = n
			a.inst.Unlock()
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if r.ContentLength > 0 && n != r.ContentLength {
		return errors.New("o download foi interrompido")
	}
	return nil
}

// arquivoDoGitHub acha, no último lançamento, o arquivo que combina com o padrão.
func arquivoDoGitHub(repo string, padrao *regexp.Regexp) (string, error) {
	r, err := cliente.Get("https://api.github.com/repos/" + repo + "/releases/latest")
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("o GitHub respondeu %d", r.StatusCode)
	}
	var v struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return "", err
	}
	for _, x := range v.Assets {
		if padrao.MatchString(x.Name) {
			return x.URL, nil
		}
	}
	return "", errors.New("não encontrei a versão para Windows")
}

func (a *App) extrair(arquivo, destino string) error {
	if err := os.MkdirAll(destino, 0o755); err != nil {
		return err
	}
	tar := filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
	if os.Getenv("SystemRoot") == "" {
		tar = "tar"
	}
	c := exec.Command(tar, "-xf", arquivo, "-C", destino)
	esconderJanela(c)
	saida, err := c.CombinedOutput()
	if err == nil {
		return nil
	}
	a.log("tar não extraiu %s: %v %s", filepath.Base(arquivo), err, saida)
	if tipoCompactado(arquivo) != "7z" {
		return err
	}
	z := filepath.Join(a.base, "emuladores", "7zr.exe")
	if _, e := os.Stat(z); e != nil {
		if e := a.baixar(seteZURL, z); e != nil {
			return e
		}
	}
	c = exec.Command(z, "x", "-y", "-o"+destino, arquivo)
	esconderJanela(c)
	if saida, err = c.CombinedOutput(); err != nil {
		a.log("7zr: %v %s", err, saida)
	}
	return err
}

// instalarTudo prepara, um de cada vez, os emuladores que faltam. O de PS3 é grande e
// exige um computador forte, então só entra quando há jogo de PS3.
func (a *App) instalarTudo() {
	est := a.estado()
	ps3 := false
	for _, j := range est.Jogos {
		ps3 = ps3 || j.Sistema == "ps3"
	}
	for _, e := range est.Emuladores {
		if e.Pronto || e.ID == "rpcs3" && !ps3 {
			continue
		}
		a.inst.Lock()
		if a.inst.Ativa {
			a.inst.Unlock()
			return
		}
		a.inst.Emu, a.inst.Ativa, a.inst.Erro, a.inst.Etapa = e.ID, true, "", "Preparando"
		a.inst.Unlock()
		a.instalar(e.ID)
	}
}

func (a *App) instalar(id string) {
	e := acharEmulador(id)
	fim := func(err error) {
		a.inst.Lock()
		a.inst.Ativa = false
		a.errosInst[id] = ""
		if err != nil {
			a.inst.Erro = "Não foi possível instalar: " + err.Error()
			a.errosInst[id] = a.inst.Erro
			a.log("instalar %s: %v", id, err)
		} else {
			a.inst.Etapa = "Pronto"
			a.log("instalado: %s", id)
		}
		a.inst.Unlock()
	}
	raiz := filepath.Join(a.base, "emuladores", id)
	tmp := filepath.Join(a.base, "emuladores", "_baixando")
	os.MkdirAll(tmp, 0o755)
	defer os.RemoveAll(tmp)

	if a.caminhoExe(e) == "" {
		var url string
		var err error
		switch id {
		case "retroarch":
			url = retroarchURL
		case "pcsx2":
			url, err = arquivoDoGitHub("PCSX2/pcsx2", regexp.MustCompile(`(?i)windows-x64.*qt\.7z$`))
		case "rpcs3":
			url, err = arquivoDoGitHub("RPCS3/rpcs3-binaries-win", regexp.MustCompile(`(?i)win64[^/]*\.7z$`))
		}
		if err != nil && reserva[id] != "" { // GitHub limitou as consultas: usa a versão conferida
			a.log("%s: %v; usando o endereço de reserva", id, err)
			url, err = reserva[id], nil
		}
		if err != nil {
			fim(err)
			return
		}
		a.log("baixando %s", url)
		a.inst.etapa("Baixando " + e.Nome)
		arq := filepath.Join(tmp, id+".7z")
		if err = a.baixar(url, arq); err == nil {
			a.inst.etapa("Extraindo " + e.Nome)
			err = a.extrair(arq, raiz)
		}
		if err == nil && a.caminhoExe(e) == "" {
			err = errors.New("o programa não apareceu depois de extrair")
		}
		if err != nil {
			fim(err)
			return
		}
	}
	dir := filepath.Dir(a.caminhoExe(e))
	switch id {
	case "pcsx2": // guarda tudo na própria pasta
		os.WriteFile(filepath.Join(dir, "portable.txt"), nil, 0o644)
		if err := a.configPCSX2(dir); err != nil {
			a.log("configurar pcsx2: %v", err)
		}
	case "retroarch":
		feitos := map[string]bool{}
		var faltou []string
		for _, s := range a.cat.Sistemas {
			if s.Emulador != "retroarch" || s.Nucleo == "" || feitos[s.Nucleo] {
				continue
			}
			feitos[s.Nucleo] = true
			nuc := filepath.Join(dir, "cores", s.Nucleo+"_libretro.dll")
			if _, err := os.Stat(nuc); err == nil {
				continue
			}
			a.inst.etapa("Baixando suporte a " + s.Nome)
			z := filepath.Join(tmp, s.Nucleo+".zip")
			err := a.baixar(fmt.Sprintf(nucleosURL, s.Nucleo), z)
			if err == nil {
				err = a.extrair(z, filepath.Join(dir, "cores"))
			}
			if err != nil { // um console sem suporte não impede os outros
				a.log("suporte a %s: %v", s.Nome, err)
				faltou = append(faltou, s.Nome)
			}
		}
		// complementos: sem eles os jogos ainda abrem, então uma falha aqui não impede o uso
		extra := func(nome, url, prova, dest string) {
			if _, err := os.Stat(prova); err == nil {
				return
			}
			a.inst.etapa("Baixando " + nome)
			z := filepath.Join(tmp, "extra.zip")
			err := a.baixar(url, z)
			if err == nil {
				err = a.extrair(z, dest)
			}
			if err != nil {
				a.log("complemento %s: %v", nome, err)
			}
		}
		extra("perfis de controle", autoconfigURL, filepath.Join(dir, "autoconfig", "dinput"), filepath.Join(dir, "autoconfig"))
		extra("arquivos do GameCube", dolphinURL, a.sysDolphin(), filepath.Join(a.base, "bios"))
		extra("fontes do PSP", ppssppURL, filepath.Join(a.base, "bios", "PPSSPP"), filepath.Join(a.base, "bios"))
		if len(faltou) > 0 {
			fim(errors.New("não foi possível baixar o suporte a " + strings.Join(faltou, ", ") + ". Os outros videogames já funcionam"))
			return
		}
	}
	fim(nil)
}

// ---- execução ----

func (a *App) comando(s Sistema, j Jogo, vaga int) (*exec.Cmd, error) {
	jogo := j.caminho
	e := acharEmulador(s.Emulador)
	if e == nil {
		return nil, errors.New("emulador desconhecido: " + s.Emulador)
	}
	exe := a.caminhoExe(e)
	if exe == "" {
		return nil, errors.New("Instale o " + e.Nome + " em Emuladores para abrir este jogo.")
	}
	if e.ID == "pcsx2" && !a.temBiosPS2() {
		return nil, errors.New("O PS2 exige a BIOS extraída do seu console. Adicione-a como se fosse um jogo.")
	}
	dir := filepath.Dir(exe)
	var args []string
	switch e.ID {
	case "retroarch":
		a.atualizarSaves(s, jogo)
		nuc := filepath.Join(dir, "cores", s.Nucleo+"_libretro.dll")
		if _, err := os.Stat(nuc); err != nil {
			return nil, errors.New("Falta o suporte a " + s.Nome + ". Em Emuladores, clique em Completar.")
		}
		if s.ID == "nds" {
			nuc = a.nucleoDS(dir, nuc)
			a.prepararMapa(jogo)
			go a.prepararMundo(jogo)
		}
		if s.Nucleo == "dolphin" {
			if _, err := os.Stat(a.sysDolphin()); err != nil {
				return nil, errors.New("Faltam arquivos de GameCube e Wii. Em Emuladores, clique em Completar.")
			}
		}
		if m := a.faltaBios(s.ID); m != "" {
			return nil, errors.New(m)
		}
		if err := a.opcoesNucleo(dir, s.ID); err != nil {
			a.log("opções: %v", err)
		}
		cfg, err := a.configRetroarch(s, vaga)
		if err != nil {
			return nil, err
		}
		args = []string{"-L", nuc, "--appendconfig", cfg, "-f", jogo}
	case "pcsx2":
		if err := a.configPCSX2(dir); err != nil {
			a.log("configurar pcsx2: %v", err)
		}
		args = []string{"-batch", "-fullscreen", "--", jogo}
	case "rpcs3":
		args = []string{"--no-gui", "--fullscreen", jogo}
	}
	c := exec.Command(exe, args...)
	c.Dir = dir
	return c, nil
}

func (a *App) temBiosPS2() bool {
	its, _ := os.ReadDir(filepath.Join(a.base, "bios"))
	for _, it := range its {
		if i, err := it.Info(); err == nil && !it.IsDir() && i.Size() >= 2<<20 && i.Size() <= 8<<20 {
			return true
		}
	}
	return false
}

// faltaBios avisa, antes de abrir, quando o console exige arquivos do próprio aparelho.
func (a *App) faltaBios(sis string) string {
	tem := func(n string) bool {
		_, err := os.Stat(filepath.Join(a.base, "bios", filepath.FromSlash(n)))
		return err == nil
	}
	switch {
	case sis == "saturn" && !tem("sega_101.bin") && !tem("mpr-17933.bin"):
		return "O Saturn exige a BIOS extraída do seu console. Adicione-a como se fosse um jogo."
	case sis == "xbox" && !(tem("xemu/mcpx_1.0.bin") && tem("xemu/Complex_4627v1.03.bin")):
		return "O Xbox exige dois arquivos de BIOS extraídos do seu console. Adicione-os como se fossem jogos."
	case sis == "vita" && !(tem("vita3k/firmware.pup") && tem("vita3k/preinst.pup")):
		return "O PS Vita exige o sistema oficial, gratuito no site da PlayStation (PSP2UPDAT.PUP e o pacote preinst)."
	}
	return ""
}

// sysDolphin é a pasta de apoio sem a qual o suporte a GameCube não funciona.
func (a *App) sysDolphin() string { return filepath.Join(a.base, "bios", "dolphin-emu", "Sys") }

func (a *App) configRetroarch(s Sistema, vaga int) (string, error) {
	p := func(x ...string) string {
		d := filepath.Join(append([]string{a.base}, x...)...)
		os.MkdirAll(d, 0o755)
		return filepath.ToSlash(d)
	}
	linhas := []string{
		`savefile_directory = "` + p("saves", s.ID) + `"`,
		`savestate_directory = "` + p("saves", s.ID, "estados") + `"`,
		`system_directory = "` + p("bios") + `"`,
		`sort_savefiles_enable = "false"`,
		`sort_savestates_enable = "false"`,
		`savestate_thumbnail_enable = "true"`,
		`autosave_interval = "30"`,
		`video_fullscreen = "true"`,
		`user_language = "7"`,
		`quit_press_twice = "false"`,
		`input_quit_gamepad_combo = "` + comboSair(a.pad) + `"`,
		`input_menu_toggle_gamepad_combo = "2"`,
		`config_save_on_exit = "false"`,
	}
	if s.ID == "wii" {
		linhas = append(linhas, `input_libretro_device_p1 = "769"`) // Wii Remote com Nunchuk
	}
	a.porta = portaLivre()
	// quem pausa o jogo fora da frente é o Fliperama (vigiarFrente), que sabe quais devem continuar;
	// cada "Salvar" cria um save novo; a lista abre quando o RetroArch grava uma captura em "pedido"
	linhas = append(linhas, `savestate_auto_index = "true"`, `savestate_max_keep = "0"`, `network_cmd_enable = "true"`, fmt.Sprintf(`network_cmd_port = "%d"`, a.porta), `pause_nonactive = "false"`, `pause_on_disconnect = "false"`,
		`screenshot_directory = "`+p("emuladores", filepath.Base(a.dirPainel(vaga)), "pedido")+`"`, `screenshots_in_content_dir = "false"`, `sort_screenshots_by_content_enable = "false"`,
		`video_gpu_screenshot = "false"`, `notification_show_save_state = "false"`, `notification_show_screenshot = "false"`, `notification_show_screenshot_flash = "0"`)
	if s.ID == "nds" { // o núcleo próprio já entrega o som no tempo certo ao acelerar
		linhas = append(linhas, `fastforward_ratio = "4.000000"`, `audio_fastforward_speedup = "false"`)
	}
	// o RetroArch abre o microfone só para ele, e os outros programas ficam sem voz
	linhas = append(linhas, `microphone_enable = "false"`)
	// o Fliperama mostra o volume e os avisos; as mensagens do RetroArch ficariam por cima
	linhas = append(linhas, fmt.Sprintf(`audio_volume = "%.6f"`, dbDoVolume(a.dados.volume())), `audio_mute_enable = "false"`,
		`menu_enable_widgets = "false"`, `video_font_enable = "false"`)
	linhas = append(linhas, `log_verbosity = "true"`, `log_to_file = "true"`, `log_to_file_timestamp = "false"`, `log_dir = "`+p("emuladores", filepath.Base(a.dirVaga("registro", vaga)))+`"`)
	linhas = append(linhas, a.linhasPainel(vaga)...)
	linhas = append(linhas, teclasRetroarch(a.controleDe(s.ID), a.atalhos())...)
	linhas = append(linhas, atalhosControle(a.pad)...)
	if s.ID == "nds" && a.pad != "xbox" {
		linhas = append(linhas, gatilhosDS()...)
	}
	arq := a.dirVaga("fliperama-retroarch", vaga) + ".cfg"
	return arq, os.WriteFile(arq, []byte(strings.Join(linhas, "\n")+"\n"), 0o644)
}
