# Fliperama

Biblioteca de jogos antigos para Windows, em português. Você adiciona o arquivo do jogo, e o
Fliperama descobre de qual videogame ele é, guarda no lugar certo, busca a capa e o abre no
emulador adequado.

![Tela inicial](docs/img/inicio.png)

**O Fliperama não contém jogos nem BIOS** e não ajuda a obtê-los. Use cópias dos jogos que
você possui.

## O que ele faz

- Instala e configura sozinho os emuladores, baixados dos sites oficiais.
- Aceita arquivos soltos, pastas, ZIP, 7z e RAR, arrastados para a janela ou colocados na
  pasta `novos jogos`.
- Reúne os jogos por empresa e videogame, com favoritos, jogados recentemente e tempo de jogo.
- Funciona com teclado e mouse ou com controle, como o de PS5; os botões mostrados
  na tela mudam conforme o que estiver em uso.
- Mostra ao lado do jogo as teclas de cada videogame e botões de salvar, volume e menu. Sempre que
  possível, a tecla é a própria letra do botão.
- Permite trocar as teclas de cada videogame e os atalhos, na tela Controles.
- Mantém até dois jogos abertos. O que está fora da frente fica pausado ou, se você preferir,
  continua rodando.
- Pede confirmação antes de fechar um jogo; apertar Esc de novo confirma.
- Salva em qualquer momento, quantas vezes você quiser, e volta a qualquer ponto por uma lista com
  imagem, data e hora (exceto PS2 e PS3, que usam os próprios emuladores, e Wii U e PS Vita).
- No Nintendo DS, mostra a tela principal grande e a de toque ao lado.
- Guarda tudo na própria pasta: jogos, saves, capas e emuladores.

![Lista de jogos](docs/img/nintendo.png)

## Videogames

| Empresa | Videogames |
|---|---|
| PlayStation | PS1, PS2, PS3, PSP, PS Vita |
| Nintendo | NES, Super Nintendo, Nintendo 64, GameCube, Wii, Wii U, Game Boy, Game Boy Color, Game Boy Advance, DS, 3DS |
| Sega | Master System, Mega Drive, Saturn |
| Outros | Xbox, PC Engine, WonderSwan e atalhos de jogos de PC |

PS2, Saturn, Xbox e PS Vita pedem a BIOS ou o sistema do seu próprio console. O PS3 usa a
atualização oficial, disponível no site da Sony. Os videogames mais novos exigem um computador
mais forte.

## Como usar

Requisito: Windows 10 ou 11, 64 bits.

1. Baixe o `Fliperama.exe` na página de [versões](https://github.com/orpinelli/fliperama/releases).
2. Coloque-o em uma pasta só dele, com espaço livre, e abra-o. Na primeira vez, ele cria as
   pastas e baixa os emuladores.
3. Clique em **Adicionar jogo**.

O programa não tem assinatura digital paga. Por isso, o Windows pode mostrar um aviso na
primeira vez. Se preferir, compile-o você mesmo, como explicado abaixo.

Para usar imagens próprias, coloque logotipos em `imagens\logos` e capas em
`imagens\capas\<videogame>`.

![Adicionar jogo](docs/img/adicionar.png)

## Como compilar

Requisito: [Go](https://go.dev/dl/) 1.26 ou mais recente.

```sh
go test .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o Fliperama.exe .
```

| Arquivo | Função |
|---|---|
| `app.go` | biblioteca, abertura dos jogos e comunicação com a tela |
| `identificar.go`, `importar.go` | descobrem o videogame e guardam o jogo |
| `emuladores.go`, `teclas.go` | instalam e configuram os emuladores |
| `painel.go`, `web/painel.js` | desenham as teclas e os botões ao lado do jogo |
| `saves.go`, `aviso.go` | lista de saves, carregamento e aviso de jogo salvo |
| `mapa.go`, `mundo.go`, `cenario.go`, `guia.go` | mapas e guia do Pokémon HeartGold, tirados da ROM do usuário |
| `sair.go` | dois jogos abertos, pausa e confirmação ao fechar |
| `capas.go` | busca as capas |
| `sistemas.json` | lista de videogames e emuladores |
| `web/index.html` | tela do aplicativo |

## Projetos utilizados

- Emuladores: [RetroArch e núcleos do Libretro](https://www.retroarch.com/),
  [PCSX2](https://pcsx2.net/) e [RPCS3](https://rpcs3.net/). São baixados dos endereços
  oficiais e mantêm as próprias licenças.
- Capas: [libretro-thumbnails](https://github.com/libretro-thumbnails/libretro-thumbnails).
- Janela: [go-webview2](https://github.com/jchv/go-webview2).

## Contribuições

O repositório é público para leitura. Sugestões podem ser enviadas por *pull request*, a
partir de um *fork*; só entram no projeto depois de aprovadas pelo dono do repositório.

## Som ao acelerar (Nintendo DS)

Nos jogos de DS, a música continua na velocidade normal quando o jogo é acelerado (até 4x). Para
isso, o Fliperama usa um núcleo próprio, derivado do melonDS DS; a mudança e o código estão em
[`nucleos`](nucleos). Se ele não funcionar no computador, o núcleo oficial é usado no lugar.

## Avisos

Projeto pessoal e gratuito, sem ligação com Sony, Nintendo, Sega, Microsoft ou os autores dos
emuladores. As marcas pertencem aos respectivos donos. Os jogos das imagens são fictícios.
