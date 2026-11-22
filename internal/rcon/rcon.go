// Package rcon fala o protocolo Source RCON, que é o que o Minecraft usa.
package rcon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	tipoResposta = 0
	tipoComando  = 2
	tipoAuth     = 3

	tamMaxPacote = 4096 + 16
)

// ErrAuth é devolvido quando a senha do RCON é recusada.
var ErrAuth = errors.New("rcon: senha recusada")

// Conn é uma conexão RCON autenticada.
type Conn struct {
	c      net.Conn
	id     int32
	limite time.Duration
}

// Conectar abre e autentica uma conexão RCON.
func Conectar(endereco, senha string, limite time.Duration) (*Conn, error) {
	if limite <= 0 {
		limite = 5 * time.Second
	}
	c, err := net.DialTimeout("tcp", endereco, limite)
	if err != nil {
		return nil, err
	}
	rc := &Conn{c: c, limite: limite}
	if err := rc.autenticar(senha); err != nil {
		c.Close()
		return nil, err
	}
	return rc, nil
}

// Fechar encerra a conexão.
func (r *Conn) Fechar() error { return r.c.Close() }

func (r *Conn) autenticar(senha string) error {
	id, err := r.enviar(tipoAuth, senha)
	if err != nil {
		return err
	}
	// O servidor pode mandar um pacote de resposta vazio antes do auth_response.
	for i := 0; i < 2; i++ {
		respID, tipo, _, err := r.receber()
		if err != nil {
			return err
		}
		if tipo == tipoResposta {
			continue
		}
		if respID == -1 {
			return ErrAuth
		}
		if respID == id {
			return nil
		}
	}
	return errors.New("rcon: resposta de autenticação inesperada")
}

// Executar roda um comando e devolve a saída.
func (r *Conn) Executar(cmd string) (string, error) {
	id, err := r.enviar(tipoComando, cmd)
	if err != nil {
		return "", err
	}
	var sb bytes.Buffer
	for {
		respID, _, corpo, err := r.receber()
		if err != nil {
			return sb.String(), err
		}
		if respID != id {
			continue
		}
		sb.WriteString(corpo)
		// Respostas longas vêm fatiadas em pacotes de até 4096 bytes; se veio
		// menos que isso, acabou.
		if len(corpo) < 4000 {
			return sb.String(), nil
		}
	}
}

func (r *Conn) enviar(tipo int32, corpo string) (int32, error) {
	r.id++
	id := r.id
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, int32(10+len(corpo)))
	binary.Write(&buf, binary.LittleEndian, id)
	binary.Write(&buf, binary.LittleEndian, tipo)
	buf.WriteString(corpo)
	buf.Write([]byte{0, 0})

	if err := r.c.SetWriteDeadline(time.Now().Add(r.limite)); err != nil {
		return 0, err
	}
	_, err := r.c.Write(buf.Bytes())
	return id, err
}

func (r *Conn) receber() (id, tipo int32, corpo string, err error) {
	if err = r.c.SetReadDeadline(time.Now().Add(r.limite)); err != nil {
		return
	}
	var tam int32
	if err = binary.Read(r.c, binary.LittleEndian, &tam); err != nil {
		return
	}
	if tam < 10 || tam > tamMaxPacote {
		err = fmt.Errorf("rcon: tamanho de pacote inválido (%d)", tam)
		return
	}
	resto := make([]byte, tam)
	if _, err = io.ReadFull(r.c, resto); err != nil {
		return
	}
	id = int32(binary.LittleEndian.Uint32(resto[0:4]))
	tipo = int32(binary.LittleEndian.Uint32(resto[4:8]))
	corpo = string(bytes.TrimRight(resto[8:], "\x00"))
	return
}

// Comando abre uma conexão, roda um comando só e fecha. É o uso normal do
// painel: uma conexão por consulta, nada de pool.
func Comando(endereco, senha, cmd string, limite time.Duration) (string, error) {
	c, err := Conectar(endereco, senha, limite)
	if err != nil {
		return "", err
	}
	defer c.Fechar()
	return c.Executar(cmd)
}
