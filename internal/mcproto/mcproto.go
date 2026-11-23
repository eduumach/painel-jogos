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

const (
	StateStatus = 1
	StateLogin  = 2
)

const maxPacketSize = 2 * 1024 * 1024

var ErrLegacy = errors.New("mcproto: ping legado (pré-1.7)")

func ReadVarInt(r io.ByteReader) (int32, error) {
	var value uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int32(value), nil
		}
	}
	return 0, errors.New("mcproto: varint maior que 5 bytes")
}

func WriteVarInt(w io.Writer, v int32) error {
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

func VarIntBytes(v int32) []byte {
	var b bytes.Buffer
	WriteVarInt(&b, v)
	return b.Bytes()
}

func ReadString(r *bufio.Reader, max int32) (string, error) {
	n, err := ReadVarInt(r)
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

func WriteString(w io.Writer, s string) error {
	if err := WriteVarInt(w, int32(len(s))); err != nil {
		return err
	}
	_, err := io.WriteString(w, s)
	return err
}

type Packet struct {
	ID   int32
	Data *bufio.Reader
}

func ReadPacket(r *bufio.Reader) (*Packet, error) {
	first, err := r.Peek(1)
	if err != nil {
		return nil, err
	}
	if first[0] == 0xFE {
		return nil, ErrLegacy
	}
	size, err := ReadVarInt(r)
	if err != nil {
		return nil, err
	}
	if size <= 0 || size > maxPacketSize {
		return nil, fmt.Errorf("mcproto: tamanho de pacote inválido (%d)", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	br := bufio.NewReader(bytes.NewReader(body))
	id, err := ReadVarInt(br)
	if err != nil {
		return nil, err
	}
	return &Packet{ID: id, Data: br}, nil
}

func WritePacket(w io.Writer, id int32, payload []byte) error {
	body := append(VarIntBytes(id), payload...)
	if err := WriteVarInt(w, int32(len(body))); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

type Handshake struct {
	Protocol  int32
	Address   string
	Port      uint16
	NextState int32
}

func ReadHandshake(r *bufio.Reader) (*Handshake, error) {
	p, err := ReadPacket(r)
	if err != nil {
		return nil, err
	}
	if p.ID != 0x00 {
		return nil, fmt.Errorf("mcproto: esperava handshake 0x00, veio 0x%02x", p.ID)
	}
	h := &Handshake{}
	if h.Protocol, err = ReadVarInt(p.Data); err != nil {
		return nil, err
	}
	if h.Address, err = ReadString(p.Data, 255); err != nil {
		return nil, err
	}
	var port uint16
	if err = binary.Read(p.Data, binary.BigEndian, &port); err != nil {
		return nil, err
	}
	h.Port = port
	if h.NextState, err = ReadVarInt(p.Data); err != nil {
		return nil, err
	}
	return h, nil
}

func ReadLoginName(r *bufio.Reader) (string, error) {
	p, err := ReadPacket(r)
	if err != nil {
		return "", err
	}
	if p.ID != 0x00 {
		return "", fmt.Errorf("mcproto: esperava login start 0x00, veio 0x%02x", p.ID)
	}
	return ReadString(p.Data, 16)
}

type statusVersion struct {
	Name     string `json:"name"`
	Protocol int32  `json:"protocol"`
}

type statusPlayers struct {
	Max    int   `json:"max"`
	Online int   `json:"online"`
	Sample []any `json:"sample"`
}

type statusResponse struct {
	Version     statusVersion     `json:"version"`
	Players     statusPlayers     `json:"players"`
	Description map[string]string `json:"description"`
}

// WriteStatus answers a Server List Ping. The protocol number is echoed back
// exactly as the client sent it, so the game does not paint "incompatible
// version" in red on the server list.
func WriteStatus(w io.Writer, clientProtocol int32, version, motd string) error {
	resp := statusResponse{
		Version:     statusVersion{Name: version, Protocol: clientProtocol},
		Players:     statusPlayers{Max: 0, Online: 0, Sample: []any{}},
		Description: map[string]string{"text": motd},
	}
	j, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	var payload bytes.Buffer
	if err := WriteString(&payload, string(j)); err != nil {
		return err
	}
	return WritePacket(w, 0x00, payload.Bytes())
}

func AnswerPing(r *bufio.Reader, w io.Writer) error {
	p, err := ReadPacket(r)
	if err != nil {
		return err
	}
	if p.ID != 0x01 {
		return nil
	}
	var payloadID int64
	if err := binary.Read(p.Data, binary.BigEndian, &payloadID); err != nil {
		return err
	}
	var payload bytes.Buffer
	binary.Write(&payload, binary.BigEndian, payloadID)
	return WritePacket(w, 0x01, payload.Bytes())
}

func RejectLogin(w io.Writer, message string) error {
	j, err := json.Marshal(map[string]string{"text": message})
	if err != nil {
		return err
	}
	var payload bytes.Buffer
	if err := WriteString(&payload, string(j)); err != nil {
		return err
	}
	return WritePacket(w, 0x00, payload.Bytes())
}
