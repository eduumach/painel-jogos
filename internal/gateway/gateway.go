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

	"painel-jogos/internal/games"
	"painel-jogos/internal/manager"
)

type Gateway struct {
	g *manager.Manager

	mu        sync.Mutex
	listeners map[string]net.Listener
	closed    bool
}

func New(g *manager.Manager) *Gateway {
	return &Gateway{g: g, listeners: map[string]net.Listener{}}
}

func (gw *Gateway) Open(ctx context.Context, id string) error {
	cfg, ok := gw.g.Config(id)
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if cfg.GamePort == 0 {
		slog.Info("gateway: servidor sem porta de jogo, sem escuta", "server", id)
		return nil
	}
	proto := gw.g.Protocol(id)
	if proto == nil && cfg.WakeOnConnect {
		return fmt.Errorf("o jogo deste servidor não sabe acordar sozinho")
	}

	gw.mu.Lock()
	if gw.closed {
		gw.mu.Unlock()
		return errors.New("gateway encerrado")
	}
	if _, existe := gw.listeners[id]; existe {
		gw.mu.Unlock()
		return nil
	}
	gw.mu.Unlock()

	ln, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.GamePort))
	if err != nil {
		return err
	}

	gw.mu.Lock()
	if gw.closed {
		gw.mu.Unlock()
		_ = ln.Close()
		return errors.New("gateway encerrado")
	}
	gw.listeners[id] = ln
	gw.mu.Unlock()

	slog.Info("gateway escutando", "server", id, "port", cfg.GamePort,
		"wake_on_connect", cfg.WakeOnConnect, "whitelist", len(cfg.Whitelist))
	go gw.accept(ctx, ln, id, proto)
	return nil
}

func (gw *Gateway) Close(id string) {
	gw.mu.Lock()
	ln := gw.listeners[id]
	delete(gw.listeners, id)
	gw.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
		slog.Info("gateway: escuta fechada", "server", id)
	}
}

func (gw *Gateway) CloseAll() {
	gw.mu.Lock()
	gw.closed = true
	listeners := gw.listeners
	gw.listeners = map[string]net.Listener{}
	gw.mu.Unlock()
	for _, ln := range listeners {
		_ = ln.Close()
	}
}

func (gw *Gateway) accept(ctx context.Context, ln net.Listener, id string, proto games.Protocol) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			slog.Error("gateway: accept falhou", "server", id, "error", err)
			time.Sleep(time.Second)
			continue
		}
		go gw.serve(ctx, c, id, proto)
	}
}

func (gw *Gateway) serve(ctx context.Context, c net.Conn, id string, proto games.Protocol) {
	defer c.Close()
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.SetNoDelay(true)
	}

	cfg, ok := gw.g.Config(id)
	if !ok {
		return
	}
	target := gw.g.Target(id)
	if target == nil {
		return
	}

	if !cfg.WakeOnConnect || proto == nil {
		if !target.Ready() {
			return
		}
		if err := forward(ctx, c, target.Backend()); err != nil {
			slog.Debug("gateway: encaminhar falhou", "server", id, "error", err)
		}
		return
	}

	if err := proto.Serve(ctx, c, cfg, target); err != nil && !isNormalEnd(err) {
		slog.Debug("gateway: conexão terminou com erro", "server", id,
			"remote", c.RemoteAddr().String(), "error", err)
	}
}

func forward(ctx context.Context, c net.Conn, backend string) error {
	if backend == "" {
		return errors.New("servidor sem endereço")
	}
	var d net.Dialer
	target, err := d.DialContext(ctx, "tcp", backend)
	if err != nil {
		return err
	}
	defer target.Close()
	fim := make(chan struct{}, 2)
	go func() { io.Copy(target, c); fim <- struct{}{} }()
	go func() { io.Copy(c, target); fim <- struct{}{} }()
	<-fim
	return nil
}

func isNormalEnd(err error) bool {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

var _ manager.PortKeeper = (*Gateway)(nil)
