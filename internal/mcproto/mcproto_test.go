package mcproto

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"
)

func TestVarIntIdaEVolta(t *testing.T) {
	// Valores da especificação do protocolo, incluindo as bordas.
	valores := []int32{0, 1, 2, 127, 128, 255, 25565, 2097151, 2147483647, -1, -2147483648}
	for _, v := range valores {
		b := VarIntBytes(v)
		r := bufio.NewReader(bytes.NewReader(b))
		volta, err := LerVarInt(r)
		if err != nil {
			t.Fatalf("LerVarInt(%d): %v", v, err)
		}
		if volta != v {
			t.Errorf("ida e volta de %d deu %d (bytes %x)", v, volta, b)
		}
	}
}

func TestStringIdaEVolta(t *testing.T) {
	for _, s := range []string{"", "localhost", "mc.dudu", "Edu_2000", "acentuação çã"} {
		var buf bytes.Buffer
		if err := EscreverString(&buf, s); err != nil {
			t.Fatal(err)
		}
		volta, err := LerString(bufio.NewReader(&buf), 255)
		if err != nil {
			t.Fatalf("LerString(%q): %v", s, err)
		}
		if volta != s {
			t.Errorf("ida e volta de %q deu %q", s, volta)
		}
	}
}

// monta o handshake como um cliente de verdade manda.
func handshakeBytes(proto int32, host string, porta uint16, proximo int32) []byte {
	var payload bytes.Buffer
	EscreverVarInt(&payload, proto)
	EscreverString(&payload, host)
	payload.Write([]byte{byte(porta >> 8), byte(porta)})
	EscreverVarInt(&payload, proximo)
	var fora bytes.Buffer
	EscreverPacote(&fora, 0x00, payload.Bytes())
	return fora.Bytes()
}

func TestLerHandshake(t *testing.T) {
	b := handshakeBytes(767, "mc.dudu", 25565, EstadoLogin)
	h, err := LerHandshake(bufio.NewReader(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	if h.Protocolo != 767 || h.Endereco != "mc.dudu" || h.Porta != 25565 || h.ProximoEst != EstadoLogin {
		t.Fatalf("handshake veio errado: %+v", h)
	}
}

func TestPingLegadoEDetectado(t *testing.T) {
	// Cliente pré-1.7 manda 0xFE. Não tratamos, mas também não podemos
	// interpretar o byte como tamanho de pacote e sair lendo lixo.
	r := bufio.NewReader(bytes.NewReader([]byte{0xFE, 0x01}))
	if _, err := LerPacote(r); err != ErrLegado {
		t.Fatalf("esperava ErrLegado, veio %v", err)
	}
}

func TestResponderStatusEcoaOProtocoloDoCliente(t *testing.T) {
	// Devolver o protocolo que o cliente mandou é o que evita o jogo pintar
	// "versão incompatível" de vermelho na lista de servidores.
	var buf bytes.Buffer
	if err := ResponderStatus(&buf, 769, "dormindo", "§bDormindo"); err != nil {
		t.Fatal(err)
	}
	p, err := LerPacote(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 0x00 {
		t.Fatalf("id do pacote: 0x%02x", p.ID)
	}
	j, err := LerString(p.Dados, 32768)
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
	EscreverString(&payload, "Edu_2000")
	payload.Write(make([]byte, 16)) // UUID, 1.20.2+
	var fora bytes.Buffer
	EscreverPacote(&fora, 0x00, payload.Bytes())

	nome, err := LerNomeLogin(bufio.NewReader(&fora))
	if err != nil {
		t.Fatal(err)
	}
	if nome != "Edu_2000" {
		t.Fatalf("nome: %q", nome)
	}
}

func TestRecusarLoginEUmChatJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := RecusarLogin(&buf, "não está na lista"); err != nil {
		t.Fatal(err)
	}
	p, err := LerPacote(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 0x00 {
		t.Fatalf("o Disconnect do login é 0x00, veio 0x%02x", p.ID)
	}
	j, _ := LerString(p.Dados, 32768)
	var m map[string]string
	if err := json.Unmarshal([]byte(j), &m); err != nil {
		t.Fatalf("json inválido: %v (%s)", err, j)
	}
	if m["text"] != "não está na lista" {
		t.Errorf("mensagem: %q", m["text"])
	}
}
