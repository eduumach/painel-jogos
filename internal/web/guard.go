package web

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"painel-jogos/internal/store"
)

const (
	loginFreeTries   = 3
	loginBlockAfter  = 5
	loginFirstBlock  = time.Minute
	loginMaxBlock    = 15 * time.Minute
	loginMaxDelay    = 2 * time.Second
	loginForgetAfter = 30 * time.Minute
)

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Rede de casa, loopback ou Tailscale (100.64/10). É o que o painel chama de
// "perto": tudo fora disso veio pela internet.
func localIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsPrivate() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
	}
	return len(ip) == net.IPv6len && ip[0] == 0xfd
}

func localAddress(r *http.Request) bool {
	return localIP(net.ParseIP(remoteIP(r)))
}

type attempts struct {
	fails  int
	blocks int
	until  time.Time
	seen   time.Time
}

// Um sleep de um segundo não segura nada contra requisições em paralelo: o
// que segura é contar por IP e fechar a porta por alguns minutos.
type loginGuard struct {
	mu   sync.Mutex
	byIP map[string]*attempts
}

func newLoginGuard() *loginGuard { return &loginGuard{byIP: map[string]*attempts{}} }

// blocked says whether this address has to wait, and for how long.
func (g *loginGuard) blocked(ip string, now time.Time) (time.Duration, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a := g.byIP[ip]
	if a == nil || now.After(a.until) {
		return 0, false
	}
	return a.until.Sub(now).Round(time.Second), true
}

// fail counts one wrong password and returns how long to wait before
// answering and, when the address just got blocked, for how long.
func (g *loginGuard) fail(ip string, now time.Time) (delay, block time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sweep(now)

	a := g.byIP[ip]
	if a == nil {
		a = &attempts{}
		g.byIP[ip] = a
	}
	a.fails++
	a.seen = now

	// Quando o castigo acaba, o endereço ganha as tentativas de novo — quem
	// esqueceu a senha não fica preso num castigo que só cresce. O que cresce
	// é o castigo seguinte, para quem insiste rodada após rodada.
	if a.fails >= loginBlockAfter {
		a.blocks++
		a.fails = 0
		block = loginFirstBlock << (a.blocks - 1)
		if block > loginMaxBlock {
			block = loginMaxBlock
		}
		a.until = now.Add(block)
		return 0, block
	}
	if a.fails > loginFreeTries {
		delay = time.Duration(a.fails-loginFreeTries) * time.Second
		if delay > loginMaxDelay {
			delay = loginMaxDelay
		}
	}
	return delay, 0
}

// succeeded clears the count: the person who knows the password must never
// find the door shut because someone else was guessing from their address.
func (g *loginGuard) succeeded(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.byIP, ip)
}

func (g *loginGuard) sweep(now time.Time) {
	for ip, a := range g.byIP {
		if now.Sub(a.seen) > loginForgetAfter && now.After(a.until) {
			delete(g.byIP, ip)
		}
	}
}

func (s *Server) localOnly() bool {
	v, ok, err := s.g.Store().Setting(store.KeyLocalOnly)
	return err == nil && ok && v == "1"
}

// localOnlyGuard is the lock that survives forgetting the port open on the
// router: with it on, anything that did not come from the home network, from
// loopback or from Tailscale is refused before reaching any handler.
func localOnlyGuard(enabled func() bool, note func(ip, path string), h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if localAddress(r) || !enabled() {
			h.ServeHTTP(w, r)
			return
		}
		ip := remoteIP(r)
		if note != nil {
			note(ip, r.URL.Path)
		}
		msg := "este painel está no modo “só rede local” e o seu endereço (" + ip +
			") está fora dela. Entre pela rede de casa ou pelo Tailscale."
		if isAPIPath(r.URL.Path) {
			writeError(w, http.StatusForbidden, msg)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintln(w, msg)
	})
}

// One line per address per minute: a scan must not drown the log.
func (s *Server) noteRefusal(ip, path string) {
	s.hostMu.Lock()
	last, seen := s.refused[ip]
	now := time.Now()
	if !seen || now.Sub(last) > time.Minute {
		s.refused[ip] = now
	}
	s.hostMu.Unlock()
	if !seen || now.Sub(last) > time.Minute {
		slog.Warn("recusado pelo modo só rede local", "remote", ip, "path", path)
	}
}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("X-Content-Type-Options", "nosniff")
		head.Set("Referrer-Policy", "no-referrer")
		head.Set("X-Frame-Options", "DENY")
		if isAPIPath(r.URL.Path) || r.URL.Path == "/mcp" {
			head.Set("Cache-Control", "no-store")
		}
		h.ServeHTTP(w, r)
	})
}

// Secure only over https: marking the cookie Secure on a plain http panel
// would make the browser drop it and nobody could log in.
func overHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	// A reverse proxy in front (Caddy, nginx) terminates TLS and says so, but
	// only a proxy on this machine is believed.
	if localAddress(r) {
		return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	}
	return false
}
