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
	typeResponse = 0
	typeCommand  = 2
	typeAuth     = 3

	maxPacketSize = 4096 + 16
)

var ErrAuth = errors.New("rcon: password recusada")

type Conn struct {
	c       net.Conn
	id      int32
	timeout time.Duration
}

func Connect(address, password string, timeout time.Duration) (*Conn, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	c, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return nil, err
	}
	rc := &Conn{c: c, timeout: timeout}
	if err := rc.authenticate(password); err != nil {
		c.Close()
		return nil, err
	}
	return rc, nil
}

func (r *Conn) Close() error { return r.c.Close() }

func (r *Conn) authenticate(password string) error {
	id, err := r.send(typeAuth, password)
	if err != nil {
		return err
	}
	for i := 0; i < 2; i++ {
		respID, kind, _, err := r.receive()
		if err != nil {
			return err
		}
		if kind == typeResponse {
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

func (r *Conn) Exec(cmd string) (string, error) {
	id, err := r.send(typeCommand, cmd)
	if err != nil {
		return "", err
	}
	var sb bytes.Buffer
	for {
		respID, _, body, err := r.receive()
		if err != nil {
			return sb.String(), err
		}
		if respID != id {
			continue
		}
		sb.WriteString(body)
		if len(body) < 4000 {
			return sb.String(), nil
		}
	}
}

func (r *Conn) send(kind int32, body string) (int32, error) {
	r.id++
	id := r.id
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, int32(10+len(body)))
	binary.Write(&buf, binary.LittleEndian, id)
	binary.Write(&buf, binary.LittleEndian, kind)
	buf.WriteString(body)
	buf.Write([]byte{0, 0})

	if err := r.c.SetWriteDeadline(time.Now().Add(r.timeout)); err != nil {
		return 0, err
	}
	_, err := r.c.Write(buf.Bytes())
	return id, err
}

func (r *Conn) receive() (id, kind int32, body string, err error) {
	if err = r.c.SetReadDeadline(time.Now().Add(r.timeout)); err != nil {
		return
	}
	var size int32
	if err = binary.Read(r.c, binary.LittleEndian, &size); err != nil {
		return
	}
	if size < 10 || size > maxPacketSize {
		err = fmt.Errorf("rcon: tamanho de pacote inválido (%d)", size)
		return
	}
	rest := make([]byte, size)
	if _, err = io.ReadFull(r.c, rest); err != nil {
		return
	}
	id = int32(binary.LittleEndian.Uint32(rest[0:4]))
	kind = int32(binary.LittleEndian.Uint32(rest[4:8]))
	body = string(bytes.TrimRight(rest[8:], "\x00"))
	return
}

func Command(address, password, cmd string, timeout time.Duration) (string, error) {
	c, err := Connect(address, password, timeout)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.Exec(cmd)
}
