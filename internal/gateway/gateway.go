// Package gateway escuta a porta do jogo no host. Ele é a porta de entrada:
// o container do jogo não publica porta nenhuma. É isso que permite responder
// "estou dormindo" quando o servidor está desligado e acordá-lo quando alguém
// da whitelist tenta entrar.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"painel-jogos/internal/gerente"
	"painel-jogos/internal/jogos"
)

// Gateway mantém uma escuta por servidor. Implementa gerente.Portaria, então
// servidor criado pela tela já ganha escuta sem reiniciar o painel.
type Gateway struct {
	g *gerente.Gerente

	mu      sync.Mutex
	escutas map[string]net.Listener
	fechado bool
}

// Novo cria o gateway.
func Novo(g *gerente.Gerente) *Gateway {
	return &Gateway{g: g, escutas: map[string]net.Listener{}}
}

// Abrir começa a escutar a porta de jogo do servidor. Implementa
// gerente.Portaria.
func (gw *Gateway) Abrir(ctx context.Context, id string) error {
	cfg, ok := gw.g.Config(id)
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if cfg.PortaJogo == 0 {
		slog.Info("gateway: servidor sem porta de jogo, sem escuta", "servidor", id)
		return nil
	}
	proto := gw.g.Protocolo(id)
	if proto == nil && cfg.WakeOnConnect {
		return fmt.Errorf("o jogo deste servidor não sabe acordar sozinho")
	}

	gw.mu.Lock()
	if gw.fechado {
		gw.mu.Unlock()
		return errors.New("gateway encerrado")
	}
	if _, existe := gw.escutas[id]; existe {
		gw.mu.Unlock()
		return nil // já escutando
	}
	gw.mu.Unlock()

	ln, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.PortaJogo))
	if err != nil {
		return err
	}

	gw.mu.Lock()
	if gw.fechado {
		gw.mu.Unlock()
		_ = ln.Close()
		return errors.New("gateway encerrado")
	}
	gw.escutas[id] = ln
	gw.mu.Unlock()

	slog.Info("gateway escutando", "servidor", id, "porta", cfg.PortaJogo,
		"wake_on_connect", cfg.WakeOnConnect, "whitelist", len(cfg.Whitelist))
	go gw.aceitar(ctx, ln, id, proto)
	return nil
}

// Fechar para de escutar a porta de um servidor. Implementa
// gerente.Portaria.
func (gw *Gateway) Fechar(id string) {
	gw.mu.Lock()
	ln := gw.escutas[id]
	delete(gw.escutas, id)
	gw.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
		slog.Info("gateway: escuta fechada", "servidor", id)
	}
}

// FecharTudo fecha todas as escutas.
func (gw *Gateway) FecharTudo() {
	gw.mu.Lock()
	gw.fechado = true
	escutas := gw.escutas
	gw.escutas = map[string]net.Listener{}
	gw.mu.Unlock()
	for _, ln := range escutas {
		_ = ln.Close()
	}
}

func (gw *Gateway) aceitar(ctx context.Context, ln net.Listener, id string, proto jogos.Protocolo) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			slog.Error("gateway: accept falhou", "servidor", id, "erro", err)
			time.Sleep(time.Second)
			continue
		}
		go gw.atender(ctx, c, id, proto)
	}
}

func (gw *Gateway) atender(ctx context.Context, c net.Conn, id string, proto jogos.Protocolo) {
	defer c.Close()
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.SetNoDelay(true)
	}

	// Config lida na hora: whitelist e MOTD mudam pela tela sem reiniciar.
	cfg, ok := gw.g.Config(id)
	if !ok {
		return
	}
	alvo := gw.g.Alvo(id)
	if alvo == nil {
		return
	}

	// Sem wake-on-connect o gateway é só um encaminhador: se o servidor não
	// está no ar, a conexão simplesmente cai.
	if !cfg.WakeOnConnect || proto == nil {
		if !alvo.Pronto() {
			return
		}
		if err := encaminhar(ctx, c, alvo.Backend()); err != nil {
			slog.Debug("gateway: encaminhar falhou", "servidor", id, "erro", err)
		}
		return
	}

	if err := proto.Atender(ctx, c, cfg, alvo); err != nil && !eFimNormal(err) {
		slog.Debug("gateway: conexão terminou com erro", "servidor", id,
			"remoto", c.RemoteAddr().String(), "erro", err)
	}
}

func encaminhar(ctx context.Context, c net.Conn, backend string) error {
	if backend == "" {
		return errors.New("servidor sem endereço")
	}
	var d net.Dialer
	alvo, err := d.DialContext(ctx, "tcp", backend)
	if err != nil {
		return err
	}
	defer alvo.Close()
	fim := make(chan struct{}, 2)
	go func() { io.Copy(alvo, c); fim <- struct{}{} }()
	go func() { io.Copy(c, alvo); fim <- struct{}{} }()
	<-fim
	return nil
}

func eFimNormal(err error) bool {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

// conferir em tempo de compilação que o gateway serve de Portaria.
var _ gerente.Portaria = (*Gateway)(nil)
