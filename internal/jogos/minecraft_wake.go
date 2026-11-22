package jogos

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"painel-jogos/internal/config"
	"painel-jogos/internal/mcproto"
)

// protoMinecraft é o wake-on-connect do Minecraft.
//
// Por que implementar aqui em vez de usar lazymc / lazymc-docker-proxy: ver
// a seção "wake-on-connect" do README. Resumo: aquelas ferramentas querem ser
// as donas do ciclo de vida do container ("managed solely by the lazymc
// container"), e o dono do ciclo de vida aqui é o painel — ele tem os botões,
// o cronômetro de inatividade e o histórico de sessões.
//
// O protocolo necessário é pequeno e congelado desde a 1.7: handshake, Server
// List Ping, ping/pong e o Disconnect do login.
type protoMinecraft struct{}

// Atender trata uma conexão de cliente do Minecraft.
func (protoMinecraft) Atender(ctx context.Context, c net.Conn, s config.Servidor, a Alvo) error {
	// Caminho normal: servidor no ar, o gateway só costura os dois lados e sai
	// da frente. Nada de parsing, nada de overhead por pacote.
	if a.Pronto() {
		return costurar(ctx, c, a.Backend(), nil)
	}

	// Servidor dormindo (ou subindo): precisamos falar o protocolo.
	grav := &gravador{r: c}
	br := bufio.NewReader(grav)

	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	h, err := mcproto.LerHandshake(br)
	if err != nil {
		if errors.Is(err, mcproto.ErrLegado) {
			return nil // ping pré-1.7: ignoramos
		}
		return err
	}

	switch h.ProximoEst {
	case mcproto.EstadoStatus:
		motd, versao := s.MotdDormindo, "dormindo"
		if a.Estado() == "subindo" {
			motd = "§e§lLigando…§r §7espere alguns segundos e entre"
			versao = "ligando"
		}
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := mcproto.ResponderStatus(c, h.Protocolo, versao, motd); err != nil {
			return err
		}
		// O cliente manda um Ping Request em seguida para medir latência.
		// Se não mandar, não é erro.
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		_ = mcproto.ResponderPing(br, c)
		return nil

	case mcproto.EstadoLogin:
		nome, err := mcproto.LerNomeLogin(br)
		if err != nil {
			nome = "?"
		}
		motivo := "wake-on-connect: tentativa de login de " + nome
		slog.Info("gateway: acordando servidor", "servidor", s.ID, "jogador", nome)
		a.Acordar(motivo)

		// Seguramos a conexão esperando o servidor ficar pronto. Acima de
		// ~30s o cliente do Minecraft desiste sozinho, por isso o limite.
		if esperarPronto(ctx, a, time.Duration(s.EsperaLoginSeg)*time.Second) {
			_ = c.SetReadDeadline(time.Time{})
			_ = c.SetWriteDeadline(time.Time{})
			// Repassa tudo que já tiramos do socket e segue costurando.
			return costurar(ctx, c, a.Backend(), grav.Bytes())
		}

		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return mcproto.RecusarLogin(c,
			"O servidor está ligando — isso leva cerca de um minuto.\n\nEntre de novo em alguns segundos.")

	default:
		return nil
	}
}

// esperarPronto espera o servidor ficar pronto, até o limite.
func esperarPronto(ctx context.Context, a Alvo, limite time.Duration) bool {
	fim := time.Now().Add(limite)
	tic := time.NewTicker(time.Second)
	defer tic.Stop()
	for {
		if a.Pronto() {
			return true
		}
		if time.Now().After(fim) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-tic.C:
		}
	}
}

// costurar liga o cliente ao servidor de jogo. `prefixo` são os bytes que já
// lemos do cliente e que o servidor ainda precisa receber.
func costurar(ctx context.Context, cliente net.Conn, backend string, prefixo []byte) error {
	if backend == "" {
		return errors.New("gateway: servidor sem endereço")
	}
	var d net.Dialer
	alvo, err := d.DialContext(ctx, "tcp", backend)
	if err != nil {
		return err
	}
	defer alvo.Close()

	if len(prefixo) > 0 {
		if _, err := alvo.Write(prefixo); err != nil {
			return err
		}
	}

	fim := make(chan error, 2)
	go func() {
		_, err := io.Copy(alvo, cliente)
		meioFechar(alvo)
		fim <- err
	}()
	go func() {
		_, err := io.Copy(cliente, alvo)
		meioFechar(cliente)
		fim <- err
	}()
	// Basta um lado terminar; o defer fecha o resto.
	<-fim
	return nil
}

func meioFechar(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.CloseWrite()
	}
}

// gravador é um io.Reader que guarda tudo que leu, para podermos repassar ao
// servidor real os bytes que o bufio já consumiu do socket.
type gravador struct {
	r   io.Reader
	buf bytes.Buffer
}

func (g *gravador) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if n > 0 {
		g.buf.Write(p[:n])
	}
	return n, err
}

func (g *gravador) Bytes() []byte { return g.buf.Bytes() }
