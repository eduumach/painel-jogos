// Package gateway escuta a porta do jogo no host. Ele é a porta de entrada:
// o container do jogo não publica porta nenhuma. É isso que permite responder
// "estou dormindo" quando o servidor está desligado e acordá-lo quando alguém
// tenta entrar.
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

	"painel-jogos/internal/config"
	"painel-jogos/internal/gerente"
	"painel-jogos/internal/jogos"
)

// Gateway é o conjunto de escutas, uma por servidor com porta_jogo definida.
type Gateway struct {
	g         *gerente.Gerente
	escutas   []net.Listener
	mu        sync.Mutex
	encerrado bool
}

// Novo cria o gateway.
func Novo(g *gerente.Gerente) *Gateway { return &Gateway{g: g} }

// Iniciar abre uma escuta TCP por servidor configurado.
func (gw *Gateway) Iniciar(ctx context.Context) error {
	for _, id := range gw.g.IDs() {
		cfg, _ := gw.g.Config(id)
		if cfg.PortaJogo == 0 {
			slog.Info("gateway: servidor sem porta_jogo, sem escuta", "servidor", id)
			continue
		}
		drv := gw.g.Driver(id)
		proto := drv.Protocolo()
		if proto == nil && cfg.WakeOnConnect {
			return fmt.Errorf("servidor %q: jogo %q não sabe acordar sozinho, tire wake_on_connect", id, cfg.Jogo)
		}
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.PortaJogo))
		if err != nil {
			gw.Fechar()
			return fmt.Errorf("escutar porta %d do servidor %q: %w", cfg.PortaJogo, id, err)
		}
		gw.mu.Lock()
		gw.escutas = append(gw.escutas, ln)
		gw.mu.Unlock()
		slog.Info("gateway escutando", "servidor", id, "porta", cfg.PortaJogo, "wake_on_connect", cfg.WakeOnConnect)
		go gw.aceitar(ctx, ln, cfg, proto)
	}
	go func() {
		<-ctx.Done()
		gw.Fechar()
	}()
	return nil
}

// Fechar fecha todas as escutas.
func (gw *Gateway) Fechar() {
	gw.mu.Lock()
	defer gw.mu.Unlock()
	if gw.encerrado {
		return
	}
	gw.encerrado = true
	for _, ln := range gw.escutas {
		_ = ln.Close()
	}
}

func (gw *Gateway) aceitar(ctx context.Context, ln net.Listener, cfg config.Servidor, proto jogos.Protocolo) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			slog.Error("gateway: accept falhou", "servidor", cfg.ID, "erro", err)
			time.Sleep(time.Second)
			continue
		}
		go gw.atender(ctx, c, cfg, proto)
	}
}

func (gw *Gateway) atender(ctx context.Context, c net.Conn, cfg config.Servidor, proto jogos.Protocolo) {
	defer c.Close()
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.SetNoDelay(true)
	}

	alvo := gw.g.Alvo(cfg.ID)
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
			slog.Debug("gateway: encaminhar falhou", "servidor", cfg.ID, "erro", err)
		}
		return
	}

	if err := proto.Atender(ctx, c, cfg, alvo); err != nil && !eFimNormal(err) {
		slog.Debug("gateway: conexão terminou com erro", "servidor", cfg.ID,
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
