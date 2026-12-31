package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Um save instantâneo guarda a memória inteira do console, inclusive o programa do jogo. Quando um
// mod ganha uma versão nova, os saves antigos continuam com o programa velho, e misturar os dois
// pode travar o jogo. Por isso, antes de abrir um jogo que tenha saves/<console>/atualizar/<jogo>.json,
// o Fliperama põe no lugar o jogo novo, se ele estiver nessa pasta, e leva cada save para a versão dele. O original fica guardado em "antes da atualizacao".

type trecho struct {
	Novo   string   `json:"novo"`
	Velhos []string `json:"velhos"`
}

type vistos struct {
	Versao string           `json:"versao"`
	Saves  map[string]int64 `json:"saves"`
}

func (a *App) atualizarSaves(s Sistema, jogo string) {
	nome := strings.TrimSuffix(filepath.Base(jogo), filepath.Ext(jogo))
	dir := filepath.Join(a.base, "saves", s.ID)
	regras, err := os.ReadFile(filepath.Join(dir, "atualizar", nome+".json"))
	if err != nil {
		return // o jogo não tem mod
	}
	if err := trocarJogo(jogo, filepath.Join(dir, "atualizar", filepath.Base(jogo)), filepath.Join(dir, "antes da atualizacao")); err != nil {
		a.log("atualizar o jogo: %v", err)
		return // sem o jogo novo, os saves também ficam como estão
	}
	var brutos []trecho
	if err := json.Unmarshal(regras, &brutos); err != nil {
		a.log("atualizar saves: %v", err)
		return
	}
	soma := sha256.Sum256(regras)
	marca := filepath.Join(dir, "atualizar", nome+".visto")
	v := vistos{}
	if b, err := os.ReadFile(marca); err == nil {
		json.Unmarshal(b, &v)
	}
	if ver := hex.EncodeToString(soma[:8]); v.Versao != ver || v.Saves == nil {
		v = vistos{ver, map[string]int64{}}
	}
	its, _ := os.ReadDir(filepath.Join(dir, "estados"))
	for _, it := range its {
		if !strings.HasPrefix(it.Name(), nome) || reSave.FindStringSubmatch(it.Name()[len(nome):]) == nil {
			continue
		}
		i, err := it.Info()
		if err != nil || v.Saves[it.Name()] == i.ModTime().UnixNano() {
			continue
		}
		arq := filepath.Join(dir, "estados", it.Name())
		mudou, err := atualizarSave(arq, filepath.Join(dir, "antes da atualizacao"), brutos)
		if err != nil { // o save fica como estava
			a.log("atualizar saves: %s: %v", it.Name(), err)
			continue
		}
		if mudou {
			a.log("atualizar saves: %s levado para a versão nova do mod", it.Name())
		}
		if i, err := os.Stat(arq); err == nil {
			v.Saves[it.Name()] = i.ModTime().UnixNano()
		}
	}
	if b, err := json.Marshal(v); err == nil {
		os.WriteFile(marca, b, 0o644)
	}
}

// trocarJogo põe no lugar a versão nova do mod, se houver uma esperando. Jogo e saves mudam no mesmo
// momento, sempre com o emulador fechado: assim nunca se misturam duas versões.
func trocarJogo(jogo, novo, copias string) error {
	if _, err := os.Stat(novo); err != nil {
		return nil
	}
	if err := os.MkdirAll(copias, 0o755); err != nil {
		return err
	}
	antigo := filepath.Join(copias, filepath.Base(jogo))
	os.Remove(antigo)
	if err := os.Rename(jogo, antigo); err != nil {
		return err
	}
	if err := os.Rename(novo, jogo); err != nil {
		os.Rename(antigo, jogo)
		return err
	}
	return nil
}

func atualizarSave(arq, copias string, trechos []trecho) (bool, error) {
	i, err := os.Stat(arq)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(arq)
	if err != nil {
		return false, err
	}
	mem, err := abrirRZIP(b)
	if err != nil {
		return false, err
	}
	mudou := false
	for _, t := range trechos {
		novo, err := hex.DecodeString(t.Novo)
		if err != nil {
			return false, err
		}
		for _, h := range t.Velhos {
			velho, err := hex.DecodeString(h)
			if err != nil || len(velho) != len(novo) || len(velho) < 16 {
				return false, errors.New("trecho inválido")
			}
			p := bytes.Index(mem, velho)
			if p < 0 {
				continue
			}
			if bytes.Contains(mem[p+1:], velho) {
				return false, errors.New("trecho repetido na memória")
			}
			copy(mem[p:], novo)
			mudou = true
		}
	}
	if !mudou {
		return false, nil
	}
	n := fecharRZIP(b, mem)
	if c, err := abrirRZIP(n); err != nil || !bytes.Equal(c, mem) {
		return false, errors.New("a conferência falhou")
	}
	if err := os.MkdirAll(copias, 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(copias, filepath.Base(arq)), b, 0o644); err != nil {
		return false, err
	}
	tmp := arq + ".novo"
	if err := os.WriteFile(tmp, n, 0o644); err != nil {
		os.Remove(tmp)
		return false, err
	}
	os.Chtimes(tmp, i.ModTime(), i.ModTime()) // a lista de saves é ordenada pela data
	if err := os.Rename(tmp, arq); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return true, nil
}

// O RetroArch grava os saves em blocos zlib: "#RZIPv", versão, "#", tamanho do bloco e tamanho total.
func abrirRZIP(b []byte) ([]byte, error) {
	const maximo = 256 << 20
	if len(b) < 20 || string(b[:6]) != "#RZIPv" {
		return nil, errors.New("save em formato desconhecido")
	}
	total := binary.LittleEndian.Uint64(b[12:])
	if total > maximo {
		return nil, errors.New("save grande demais")
	}
	o := bytes.NewBuffer(make([]byte, 0, total))
	for p := 20; p < len(b); {
		if p+4 > len(b) {
			return nil, errors.New("save incompleto")
		}
		n := int(le32(b, p))
		if p += 4; n > len(b)-p {
			return nil, errors.New("save incompleto")
		}
		z, err := zlib.NewReader(bytes.NewReader(b[p : p+n]))
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(o, io.LimitReader(z, maximo-int64(o.Len())+1)); err != nil {
			return nil, err
		}
		p += n
	}
	if uint64(o.Len()) != total {
		return nil, fmt.Errorf("save incompleto: %d de %d", o.Len(), total)
	}
	return o.Bytes(), nil
}

func fecharRZIP(antes, mem []byte) []byte {
	bloco := int(le32(antes, 8))
	if bloco <= 0 {
		bloco = 128 << 10
	}
	var o bytes.Buffer
	o.Write(antes[:20])
	for i := 0; i < len(mem); i += bloco {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write(mem[i:min(i+bloco, len(mem))])
		w.Close()
		binary.Write(&o, binary.LittleEndian, uint32(z.Len()))
		o.Write(z.Bytes())
	}
	return o.Bytes()
}
