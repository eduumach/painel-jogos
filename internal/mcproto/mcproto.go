// Package mcproto implementa o pedacinho do protocolo do Minecraft que o
// gateway precisa: handshake, Server List Ping, ping/pong e o disconnect de
// login. Nada disso mudou desde a 1.7, por isso dá para escrever à mão em vez
// de depender de uma biblioteca.
package mcproto

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Estados do campo "next state" do handshake.
const (
	EstadoStatus = 1
	EstadoLogin  = 2
)

const tamMaxPacote = 2 * 1024 * 1024

// ErrLegado indica um ping do protocolo antigo (0xFE), que não tratamos.
var ErrLegado = errors.New("mcproto: ping legado (pré-1.7)")

// ---------------------------------------------------------------- varint

// LerVarInt lê um VarInt do protocolo do Minecraft.
func LerVarInt(r io.ByteReader) (int32, error) {
	var valor uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		valor |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int32(valor), nil
		}
	}
	return 0, errors.New("mcproto: varint maior que 5 bytes")
}

// EscreverVarInt escreve um VarInt.
func EscreverVarInt(w io.Writer, v int32) error {
	u := uint32(v)
	var buf [5]byte
	n := 0
	for {
		b := byte(u & 0x7F)
		u >>= 7
		if u != 0 {
			b |= 0x80
		}
		buf[n] = b
		n++
		if u == 0 {
			break
		}
	}
	_, err := w.Write(buf[:n])
	return err
}

// VarIntBytes devolve o VarInt serializado.
func VarIntBytes(v int32) []byte {
	var b bytes.Buffer
	EscreverVarInt(&b, v)
	return b.Bytes()
}

// LerString lê uma string com tamanho em VarInt.
func LerString(r *bufio.Reader, max int32) (string, error) {
	n, err := LerVarInt(r)
	if err != nil {
		return "", err
	}
	if n < 0 || n > max {
		return "", fmt.Errorf("mcproto: string de tamanho inválido (%d)", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return string(b), nil
}

// EscreverString escreve uma string com tamanho em VarInt.
func EscreverString(w io.Writer, s string) error {
	if err := EscreverVarInt(w, int32(len(s))); err != nil {
		return err
	}
	_, err := io.WriteString(w, s)
	return err
}

// ---------------------------------------------------------------- pacotes

// Pacote é um pacote sem compressão: id + payload.
type Pacote struct {
	ID    int32
	Dados *bufio.Reader
}

// LerPacote lê um pacote (tamanho VarInt + id VarInt + payload).
func LerPacote(r *bufio.Reader) (*Pacote, error) {
	primeiro, err := r.Peek(1)
	if err != nil {
		return nil, err
	}
	if primeiro[0] == 0xFE {
		return nil, ErrLegado
	}
	tam, err := LerVarInt(r)
	if err != nil {
		return nil, err
	}
	if tam <= 0 || tam > tamMaxPacote {
		return nil, fmt.Errorf("mcproto: tamanho de pacote inválido (%d)", tam)
	}
	corpo := make([]byte, tam)
	if _, err := io.ReadFull(r, corpo); err != nil {
		return nil, err
	}
	br := bufio.NewReader(bytes.NewReader(corpo))
	id, err := LerVarInt(br)
	if err != nil {
		return nil, err
	}
	return &Pacote{ID: id, Dados: br}, nil
}

// EscreverPacote escreve um pacote com o id e o payload dados.
func EscreverPacote(w io.Writer, id int32, payload []byte) error {
	corpo := append(VarIntBytes(id), payload...)
	if err := EscreverVarInt(w, int32(len(corpo))); err != nil {
		return err
	}
	_, err := w.Write(corpo)
	return err
}

// -------------------------------------------------------------- handshake

// Handshake é o primeiro pacote que todo cliente manda.
type Handshake struct {
	Protocolo  int32
	Endereco   string
	Porta      uint16
	ProximoEst int32
}

// LerHandshake lê o pacote de handshake (0x00 no estado inicial).
func LerHandshake(r *bufio.Reader) (*Handshake, error) {
	p, err := LerPacote(r)
	if err != nil {
		return nil, err
	}
	if p.ID != 0x00 {
		return nil, fmt.Errorf("mcproto: esperava handshake 0x00, veio 0x%02x", p.ID)
	}
	h := &Handshake{}
	if h.Protocolo, err = LerVarInt(p.Dados); err != nil {
		return nil, err
	}
	if h.Endereco, err = LerString(p.Dados, 255); err != nil {
		return nil, err
	}
	var porta uint16
	if err = binary.Read(p.Dados, binary.BigEndian, &porta); err != nil {
		return nil, err
	}
	h.Porta = porta
	if h.ProximoEst, err = LerVarInt(p.Dados); err != nil {
		return nil, err
	}
	return h, nil
}

// LerNomeLogin lê o Login Start (0x00 no estado de login) e devolve o nick.
// Vale para todas as versões: o nome é sempre o primeiro campo.
func LerNomeLogin(r *bufio.Reader) (string, error) {
	p, err := LerPacote(r)
	if err != nil {
		return "", err
	}
	if p.ID != 0x00 {
		return "", fmt.Errorf("mcproto: esperava login start 0x00, veio 0x%02x", p.ID)
	}
	return LerString(p.Dados, 16)
}

// ----------------------------------------------------------------- status

type statusVersao struct {
	Name     string `json:"name"`
	Protocol int32  `json:"protocol"`
}

type statusJogadores struct {
	Max    int   `json:"max"`
	Online int   `json:"online"`
	Sample []any `json:"sample"`
}

type statusResposta struct {
	Version     statusVersao      `json:"version"`
	Players     statusJogadores   `json:"players"`
	Description map[string]string `json:"description"`
}

// ResponderStatus responde um Server List Ping com o MOTD dado. O número de
// protocolo é devolvido igual ao que o cliente mandou, para o jogo não pintar
// "versão incompatível" de vermelho na lista de servidores.
func ResponderStatus(w io.Writer, protocoloCliente int32, versao, motd string) error {
	resp := statusResposta{
		Version:     statusVersao{Name: versao, Protocol: protocoloCliente},
		Players:     statusJogadores{Max: 0, Online: 0, Sample: []any{}},
		Description: map[string]string{"text": motd},
	}
	j, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	var payload bytes.Buffer
	if err := EscreverString(&payload, string(j)); err != nil {
		return err
	}
	return EscreverPacote(w, 0x00, payload.Bytes())
}

// ResponderPing responde o Ping Request (0x01) que o cliente manda depois do
// status, para medir o ping. Se o cliente não mandar nada, não é erro.
func ResponderPing(r *bufio.Reader, w io.Writer) error {
	p, err := LerPacote(r)
	if err != nil {
		return err
	}
	if p.ID != 0x01 {
		return nil
	}
	var carga int64
	if err := binary.Read(p.Dados, binary.BigEndian, &carga); err != nil {
		return err
	}
	var payload bytes.Buffer
	binary.Write(&payload, binary.BigEndian, carga)
	return EscreverPacote(w, 0x01, payload.Bytes())
}

// RecusarLogin manda o Disconnect do estado de login (0x00) com uma mensagem.
// É assim que o jogador vê "estou ligando, entre de novo" na tela.
func RecusarLogin(w io.Writer, mensagem string) error {
	j, err := json.Marshal(map[string]string{"text": mensagem})
	if err != nil {
		return err
	}
	var payload bytes.Buffer
	if err := EscreverString(&payload, string(j)); err != nil {
		return err
	}
	return EscreverPacote(w, 0x00, payload.Bytes())
}
