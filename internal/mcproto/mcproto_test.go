package mcproto

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"
)

func TestVarIntIdaEVolta(t *testing.T) {
	values := []int32{0, 1, 2, 127, 128, 255, 25565, 2097151, 2147483647, -1, -2147483648}
	for _, v := range values {
		b := VarIntBytes(v)
		r := bufio.NewReader(bytes.NewReader(b))
		volta, err := ReadVarInt(r)
		if err != nil {
			t.Fatalf("ReadVarInt(%d): %v", v, err)
		}
		if volta != v {
			t.Errorf("ida e volta de %d deu %d (bytes %x)", v, volta, b)
		}
	}
}

func TestStringIdaEVolta(t *testing.T) {
	for _, s := range []string{"", "localhost", "mc.dudu", "Edu_2000", "acentuação çã"} {
		var buf bytes.Buffer
		if err := WriteString(&buf, s); err != nil {
			t.Fatal(err)
		}
		volta, err := ReadString(bufio.NewReader(&buf), 255)
		if err != nil {
			t.Fatalf("ReadString(%q): %v", s, err)
		}
		if volta != s {
			t.Errorf("ida e volta de %q deu %q", s, volta)
		}
	}
}

func handshakeBytes(proto int32, host string, port uint16, next int32) []byte {
	var payload bytes.Buffer
	WriteVarInt(&payload, proto)
	WriteString(&payload, host)
	payload.Write([]byte{byte(port >> 8), byte(port)})
	WriteVarInt(&payload, next)
	var buf bytes.Buffer
	WritePacket(&buf, 0x00, payload.Bytes())
	return buf.Bytes()
}

func TestLerHandshake(t *testing.T) {
	b := handshakeBytes(767, "mc.dudu", 25565, StateLogin)
	h, err := ReadHandshake(bufio.NewReader(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	if h.Protocol != 767 || h.Address != "mc.dudu" || h.Port != 25565 || h.NextState != StateLogin {
		t.Fatalf("handshake veio errado: %+v", h)
	}
}

func TestPingLegadoEDetectado(t *testing.T) {
	r := bufio.NewReader(bytes.NewReader([]byte{0xFE, 0x01}))
	if _, err := ReadPacket(r); err != ErrLegacy {
		t.Fatalf("esperava ErrLegacy, veio %v", err)
	}
}

func TestResponderStatusEcoaOProtocoloDoCliente(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteStatus(&buf, 769, "dormindo", "§bDormindo"); err != nil {
		t.Fatal(err)
	}
	p, err := ReadPacket(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 0x00 {
		t.Fatalf("id do pacote: 0x%02x", p.ID)
	}
	j, err := ReadString(p.Data, 32768)
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int32  `json:"protocol"`
		} `json:"version"`
		Players     struct{ Max, Online int } `json:"players"`
		Description struct{ Text string }     `json:"description"`
	}
	if err := json.Unmarshal([]byte(j), &resp); err != nil {
		t.Fatalf("json inválido: %v (%s)", err, j)
	}
	if resp.Version.Protocol != 769 {
		t.Errorf("protocolo ecoado: %d, queria 769", resp.Version.Protocol)
	}
	if resp.Description.Text != "§bDormindo" {
		t.Errorf("MOTD: %q", resp.Description.Text)
	}
}

func TestLerNomeLogin(t *testing.T) {
	var payload bytes.Buffer
	WriteString(&payload, "Edu_2000")
	payload.Write(make([]byte, 16))
	var buf bytes.Buffer
	WritePacket(&buf, 0x00, payload.Bytes())

	name, err := ReadLoginName(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if name != "Edu_2000" {
		t.Fatalf("nome: %q", name)
	}
}

func TestRecusarLoginEUmChatJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := RejectLogin(&buf, "não está na lista"); err != nil {
		t.Fatal(err)
	}
	p, err := ReadPacket(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 0x00 {
		t.Fatalf("o Disconnect do login é 0x00, veio 0x%02x", p.ID)
	}
	j, _ := ReadString(p.Data, 32768)
	var m map[string]string
	if err := json.Unmarshal([]byte(j), &m); err != nil {
		t.Fatalf("json inválido: %v (%s)", err, j)
	}
	if m["text"] != "não está na lista" {
		t.Errorf("message: %q", m["text"])
	}
}
