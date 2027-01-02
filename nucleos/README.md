# Núcleo de Nintendo DS com som em tempo real

`melondsds.gz` é o [melonDS DS](https://github.com/JesseTG/melonds-ds) 1.4.0, de Jesse Talavera,
baseado no [melonDS](https://github.com/melonDS-emu/melonDS), com três mudanças: ao acelerar o jogo,
a música e os efeitos continuam na velocidade e no tom normais; e, na disposição de tela grande, a
tela pequena fica embaixo, com o mapa do jogo e os Pokémon da região acima dela; e, no Pokéathlon do
Pokémon HeartGold modificado, a equipe do jogador compete sozinha.

O núcleo é licenciado pela **GPL-3.0**. O código correspondente é o das versões abaixo com os dois
arquivos `.patch` desta pasta:

| Projeto | Versão | Mudança |
|---|---|---|
| melonDS DS | `f394adbacb5722ee97c1b37c8064da9a25818310` | `melonds-ds.patch` |
| melonDS | `16f127dbb587a73371827ce79689c5d237c4b59b` | `melonds.patch` |

## Como funciona

Os jogos de DS que usam a biblioteca de som da Nintendo tocam a música nota a nota, a partir de um
relógio de 192 vezes por segundo guardado na memória do console. Durante a aceleração, o núcleo
atrasa esse relógio e o circuito de som na mesma proporção em que o jogo acelera, conforme a
velocidade realmente alcançada. Jogos que controlam o som de outra forma não são alterados. Os
saves feitos durante a aceleração guardam o relógio normal.

O mapa existe para o Pokémon HeartGold. O Fliperama tira o desenho, os nomes e as cidades da ROM do
próprio usuário (`mapa.go`). O núcleo só lê a memória do console, para marcar onde o jogador está e
mostrar quais Pokémon podem aparecer no mato, na caverna ou na água em volta dele.
Com o mapa do Pokégear aberto, pelo celular ou por Voar, a tela grande mostra o mundo visto de cima
(`render/worldmap.cpp`) e um guia do lugar escolhido: o que há nele, o que as lojas vendem e quais
Pokémon aparecem, com a chance e o horário. O Fliperama desenha tudo a partir dos modelos em 3D da ROM do
usuário (`cenario.go`, `mundo.go` e `guia.go`), uma vez só. X ou um clique no mapa muda entre três tamanhos, e
arrastar com o mouse move o mapa; R, L ou um clique no guia muda a página. O personagem do jogador
aparece no lugar em que está. Os lendários soltos aparecem na rota em que estão ou, fora da vista,
na borda do mapa, com uma seta na direção deles.
Ao passar o mouse sobre o mapa, o lugar apontado se acende e mostra o nome. No canto, o dia e a hora do jogo.
No minigame Vira-Voltorb, as cartas 2 e 3 ainda viradas para baixo brilham em dourado.

No Pokéathlon, o jogador escolhe a equipe e assiste (`core/autopilot.cpp`). Em cinco provas, a lógica
que o jogo usa para os adversários passa a cuidar também da equipe do jogador; nas outras cinco, o
núcleo lê as posições na memória e move uma caneta virtual. A equipe compete com os atributos no
máximo, os adversários com os atributos no mínimo, e nenhum deles termina à frente. Tocar na tela
devolve o controle por dois segundos. O botão Bot, na barra acima do jogo, ou a tecla F7 liga e
desliga o piloto; a escolha fica guardada. No jogo original, ele começa desligado.

## Como compilar

```sh
git clone https://github.com/JesseTG/melonds-ds && cd melonds-ds
git checkout f394adbacb5722ee97c1b37c8064da9a25818310
git apply caminho/melonds-ds.patch
cmake -B build -DCMAKE_BUILD_TYPE=Release        # baixa o melonDS em build/_deps/melonds-src
git -C build/_deps/melonds-src apply caminho/melonds.patch
cmake --build build
```

Para Windows, use o mingw-w64 (variante posix), com ligação estática. Depois, compacte a DLL com
`gzip -9` como `melondsds.gz`.
