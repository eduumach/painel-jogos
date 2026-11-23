package games

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"painel-jogos/internal/mcproto"
	"painel-jogos/internal/model"
)

// minecraftProtocol is wake-on-connect for Minecraft.
//
// Why this is implemented here instead of using lazymc / lazymc-docker-proxy:
// those tools want to own the container lifecycle ("managed solely by the
// lazymc container"), and here the owner is the panel — it has the buttons,
// the idle timer, the whitelist and the session history. Two processes
// deciding when to start and stop the same container is a guaranteed fight.
//
// The game port is exposed to the internet, so the rules are:
//
//   - a Server List Ping NEVER starts anything; every bot on the internet
//     makes that request and all it gets is the "sleeping" MOTD;
//   - only the login packet may wake the server, and only if the name is on
//     the whitelist. A refusal is recorded in the history.
//
// Known limit: at the login stage the name has not been verified with Mojang
// yet (authentication happens later), so somebody who knows a whitelisted
// nick can wake the server — but cannot get in, because the server runs with
// online-mode and the whitelist. The wake cooldown and the idle shutdown are
// what bound the damage.
type minecraftProtocol struct{}

func (minecraftProtocol) Serve(ctx context.Context, c net.Conn, s model.Server, a Target) error {
	if a.Ready() {
		return splice(ctx, c, a.Backend(), nil)
	}

	rec := &recorder{r: c}
	br := bufio.NewReader(rec)

	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	h, err := mcproto.ReadHandshake(br)
	if err != nil {
		if errors.Is(err, mcproto.ErrLegacy) {
			return nil
		}
		return err
	}

	switch h.NextState {
	case mcproto.StateStatus:
		return replySleeping(c, br, h, s, a)
	case mcproto.StateLogin:
		return handleLogin(ctx, c, br, rec, s, a)
	default:
		return nil
	}
}

func replySleeping(c net.Conn, br *bufio.Reader, h *mcproto.Handshake, s model.Server, a Target) error {
	motd, versao := s.SleepingMOTD, "dormindo"
	if a.State() == "starting" {
		motd = "§e§lLigando…§r §7espere alguns segundos e entre"
		versao = "starting"
	}
	// After the handshake the client sends a Status Request and only then
	// waits for the answer. Best-effort read: if it sends nothing, we answer
	// anyway.
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, _ = mcproto.ReadPacket(br)

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := mcproto.WriteStatus(c, h.Protocol, versao, motd); err != nil {
		return err
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = mcproto.AnswerPing(br, c)
	return nil
}

func handleLogin(ctx context.Context, c net.Conn, br *bufio.Reader, rec *recorder, s model.Server, a Target) error {
	name, err := mcproto.ReadLoginName(br)
	if err != nil || name == "" {
		a.Refused("?", remoteIP(c), "pacote de login ilegível")
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return mcproto.RejectLogin(c, "Não entendi seu pedido de entrada.")
	}

	if ok, porque := a.MayWake(name); !ok {
		a.Refused(name, remoteIP(c), porque)
		slog.Warn("gateway: login recusado", "server", s.ID, "player", name,
			"remoteIP", remoteIP(c), "reason", porque)
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return mcproto.RejectLogin(c, refusalMessage(porque))
	}

	slog.Info("gateway: acordando servidor", "server", s.ID, "player", name, "remoteIP", remoteIP(c))
	a.Wake(name, "login de "+name+" ("+remoteIP(c)+")")

	if waitReady(ctx, a, time.Duration(s.LoginWaitSeconds)*time.Second) {
		_ = c.SetReadDeadline(time.Time{})
		_ = c.SetWriteDeadline(time.Time{})
		return splice(ctx, c, a.Backend(), rec.Bytes())
	}

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return mcproto.RejectLogin(c,
		"O servidor está ligando — isso leva cerca de um minuto.\n\nEntre de novo em alguns segundos.")
}

func refusalMessage(reason string) string {
	switch reason {
	case reasonNotWhitelisted:
		return "Você não está na lista de quem pode jogar neste servidor.\n\nPeça para o dono te adicionar."
	case reasonEmptyWhitelist:
		return "Este servidor ainda não tem ninguém na lista de jogadores.\n\nO dono precisa configurar isso no painel."
	case reasonWakeCooldown:
		return "Alguém acabou de pedir para ligar o servidor.\n\nEspere um pouco e entre de novo."
	default:
		return "Não foi possível ligar o servidor agora."
	}
}

const (
	reasonNotWhitelisted = "not_whitelisted"
	reasonEmptyWhitelist = "empty_whitelist"
	reasonWakeCooldown   = "wake_cooldown"
)

const (
	ReasonNotWhitelisted = reasonNotWhitelisted
	ReasonEmptyWhitelist = reasonEmptyWhitelist
	ReasonWakeCooldown   = reasonWakeCooldown
)

func remoteIP(c net.Conn) string {
	if c.RemoteAddr() == nil {
		return "?"
	}
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return c.RemoteAddr().String()
	}
	return host
}

func waitReady(ctx context.Context, a Target, limit time.Duration) bool {
	done := time.Now().Add(limit)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if a.Ready() {
			return true
		}
		if time.Now().After(done) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
}

func splice(ctx context.Context, client net.Conn, backend string, prefix []byte) error {
	if backend == "" {
		return errors.New("gateway: servidor sem endereço")
	}
	var d net.Dialer
	target, err := d.DialContext(ctx, "tcp", backend)
	if err != nil {
		return err
	}
	defer target.Close()

	if len(prefix) > 0 {
		if _, err := target.Write(prefix); err != nil {
			return err
		}
	}

	done := make(chan error, 2)
	go func() {
		_, err := io.Copy(target, client)
		halfClose(target)
		done <- err
	}()
	go func() {
		_, err := io.Copy(client, target)
		halfClose(client)
		done <- err
	}()
	<-done
	return nil
}

func halfClose(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.CloseWrite()
	}
}

// recorder keeps every byte read from the socket so the handshake already
// consumed (including whatever bufio read ahead) can be replayed into the
// real server once the connection is spliced.
type recorder struct {
	r   io.Reader
	buf bytes.Buffer
}

func (g *recorder) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if n > 0 {
		g.buf.Write(p[:n])
	}
	return n, err
}

func (g *recorder) Bytes() []byte { return g.buf.Bytes() }
