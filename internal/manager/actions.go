package manager

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"painel-jogos/internal/games"
	"painel-jogos/internal/model"
	"painel-jogos/internal/rcon"
	"painel-jogos/internal/templates"
)

func (g *Manager) StartServer(ctx context.Context, id, reason string) error {
	s, err := g.beginAction(id)
	if err != nil {
		return err
	}
	g.setAction(s, "preparing")
	g.beginPhases(s)
	go func() {
		defer s.opMu.Unlock()
		defer g.setAction(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		s.mu.RUnlock()

		if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
			g.failed(s, "ligar", fmt.Errorf("criar pasta de dados: %w", err))
			return
		}
		created, err := g.dk.Ensure(ctx, tpl.Spec(cfg, g.op.Network))
		if err != nil {
			g.failed(s, "ligar", err)
			return
		}
		if created {
			_ = g.st.LogEvent(id, "container_created", cfg.Image+" em "+cfg.DataDir)
			slog.Info("container criado", "server", id, "image", cfg.Image)
		}
		g.setAction(s, "starting")
		if err := g.dk.Start(ctx, cfg.ContainerName()); err != nil {
			g.failed(s, "ligar", err)
			return
		}
		s.mu.Lock()
		s.state = Starting
		s.emptySince = nil
		s.crash = ""
		s.mu.Unlock()
		_ = g.st.LogEvent(id, "started", reason)
		slog.Info("servidor ligado", "server", id, "reason", reason)
		g.refreshState(ctx, s)
		g.notify()
	}()
	return nil
}

func (g *Manager) StopServer(ctx context.Context, id, reason string) error {
	s, err := g.beginAction(id)
	if err != nil {
		return err
	}
	g.setAction(s, "stopping")
	go func() {
		defer s.opMu.Unlock()
		defer g.setAction(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		inside := append([]string(nil), s.players...)
		containerName := s.cfg.ContainerName()
		s.mu.RUnlock()

		if err := g.dk.Stop(ctx, containerName, stopTimeoutSeconds); err != nil {
			g.failed(s, "parar", err)
			return
		}
		n, _ := g.st.CloseAllSessions(id, time.Now(), "servidor desligado: "+reason)
		detail := reason
		if n > 0 {
			detail = fmt.Sprintf("%s — %d jogador(es) dentro (%s)", reason, n, strings.Join(inside, ", "))
		}
		_ = g.st.LogEvent(id, "stopped", detail)
		slog.Info("servidor desligado", "server", id, "reason", reason)
		s.mu.Lock()
		s.state, s.ip, s.players, s.memoryMB, s.emptySince = Stopped, "", nil, 0, nil
		s.phase, s.phases = "", nil
		s.mu.Unlock()
		g.notify()
	}()
	return nil
}

func (g *Manager) RestartServer(ctx context.Context, id, reason string) error {
	s, err := g.beginAction(id)
	if err != nil {
		return err
	}
	g.setAction(s, "restarting")
	g.beginPhases(s)
	go func() {
		defer s.opMu.Unlock()
		defer g.setAction(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		s.mu.RUnlock()

		if _, err := g.dk.Ensure(ctx, tpl.Spec(cfg, g.op.Network)); err != nil {
			g.failed(s, "reiniciar", err)
			return
		}
		if err := g.dk.Restart(ctx, cfg.ContainerName(), stopTimeoutSeconds); err != nil {
			g.failed(s, "reiniciar", err)
			return
		}
		n, _ := g.st.CloseAllSessions(id, time.Now(), "servidor reiniciado: "+reason)
		detail := reason
		if n > 0 {
			detail = fmt.Sprintf("%s — %d sessão(ões) fechada(s) no reinício", reason, n)
		}
		_ = g.st.LogEvent(id, "restarted", detail)
		slog.Info("servidor reiniciado", "server", id, "reason", reason)
		s.mu.Lock()
		s.state = Starting
		s.emptySince = nil
		s.mu.Unlock()
		g.refreshState(ctx, s)
		g.notify()
	}()
	return nil
}

func (g *Manager) beginAction(id string) (*serverState, error) {
	s := g.find(id)
	if s == nil {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if s.cfg.Demo.Active {
		return nil, fmt.Errorf("%q é um servidor de demonstração: o painel não liga container por causa dele", id)
	}
	if !s.opMu.TryLock() {
		return nil, fmt.Errorf("já tem uma operação em andamento nesse servidor")
	}
	return s, nil
}

// PortTakenError says which server already holds the port, so the screen can
// name it instead of a bare "port in use".
type PortTakenError struct {
	Port       int
	ServerID   string
	ServerName string
}

func (e *PortTakenError) Error() string {
	return fmt.Sprintf("a porta %d já é do servidor %q (id %s) — escolha outra porta, ou mude a porta daquele servidor primeiro",
		e.Port, e.ServerName, e.ServerID)
}

// DataDirExistsError is returned when the data directory already has content,
// which usually means the world of a server that was removed from the panel.
// Creating on top of it has to be an explicit choice: the panel never deletes
// a world on its own.
type DataDirExistsError struct {
	Dir   string
	Items int
}

func (e *DataDirExistsError) Error() string {
	return fmt.Sprintf("a pasta de dados %s já existe e tem %d item(ns) dentro — provavelmente é o mundo de um servidor que foi removido do painel. Para usar esse mundo, marque \"reaproveitar a pasta\"; para começar do zero, escolha outro nome. O painel nunca apaga mundo sozinho.",
		e.Dir, e.Items)
}

func dirItemCount(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return len(entries), nil
}

func (g *Manager) CreateServer(ctx context.Context, templateID, id string, answers map[string]string, reuseDataDir bool) (model.Server, error) {
	var zero model.Server

	tpl, ok := templates.Find(templateID)
	if !ok {
		return zero, fmt.Errorf("template %q não existe", templateID)
	}
	if games.Find(tpl.Engine) == nil {
		return zero, fmt.Errorf("o template %q pede o motor %q, que ainda não está implementado", tpl.ID, tpl.Engine)
	}
	if id == "" {
		id = idFromName(answers["name"])
	}
	if !model.ValidID(id) {
		return zero, fmt.Errorf("id %q inválido: use minúsculas, números e hífen", id)
	}
	if g.find(id) != nil {
		return zero, fmt.Errorf("já existe um servidor com o id %q", id)
	}
	if _, exists, err := g.st.Server(id); err != nil {
		return zero, err
	} else if exists {
		return zero, fmt.Errorf("já existe um servidor com o id %q", id)
	}

	srv, err := tpl.Apply(id, answers, g.op.ServersDir())
	if err != nil {
		return zero, err
	}
	srv.RconPassword = randomPassword()
	if err := srv.Validate(); err != nil {
		return zero, err
	}
	if len(srv.Whitelist) == 0 {
		return zero, fmt.Errorf("a whitelist não pode ficar vazia: é ela que decide quem acorda e quem entra no servidor")
	}
	if srv.GamePort != 0 {
		other, err := g.st.PortInUse(srv.GamePort, srv.ID)
		if err != nil {
			return zero, err
		}
		if other != "" {
			return zero, &PortTakenError{Port: srv.GamePort, ServerID: other, ServerName: g.nameOf(other)}
		}
	}

	items, err := dirItemCount(srv.DataDir)
	if err != nil {
		return zero, fmt.Errorf("ler a pasta de dados %s: %w", srv.DataDir, err)
	}
	if items > 0 && !reuseDataDir {
		return zero, &DataDirExistsError{Dir: srv.DataDir, Items: items}
	}
	if err := os.MkdirAll(srv.DataDir, 0o755); err != nil {
		return zero, fmt.Errorf("criar pasta de dados %s: %w", srv.DataDir, err)
	}
	if err := g.st.CreateServer(srv); err != nil {
		return zero, err
	}
	if err := g.register(srv); err != nil {
		return zero, err
	}
	s := g.find(srv.ID)
	g.openPort(s)
	g.startLogWatcher(g.ctx, s)

	detail := fmt.Sprintf("do template %q, pasta %s", tpl.ID, srv.DataDir)
	if items > 0 {
		detail += fmt.Sprintf(" (reaproveitando %d item(ns) que já estavam lá)", items)
	}
	_ = g.st.LogEvent(srv.ID, "created", detail)
	slog.Info("servidor criado", "server", srv.ID, "template", tpl.ID, "dir", srv.DataDir, "reused_dir", items > 0)
	g.notify()
	return srv, nil
}

// nameOf is the display name of a registered server, falling back to the id.
func (g *Manager) nameOf(id string) string {
	if s := g.find(id); s != nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.cfg.Name
	}
	if srv, exists, err := g.st.Server(id); err == nil && exists {
		return srv.Name
	}
	return id
}

// RemoveServer drops the record and the container. It never deletes the data
// directory: the panel cannot know whether that world is precious, so the
// path is returned instead and removing it stays a manual decision.
func (g *Manager) RemoveServer(ctx context.Context, id string) (string, error) {
	s := g.find(id)
	if s == nil {
		return "", fmt.Errorf("servidor %q não existe", id)
	}
	s.mu.RLock()
	cfg := s.cfg
	cancel := s.cancelLog
	s.mu.RUnlock()

	if !cfg.Demo.Active {
		if err := g.dk.Stop(ctx, cfg.ContainerName(), stopTimeoutSeconds); err != nil {
			slog.Warn("remover: parar container falhou (seguindo)", "server", id, "error", err)
		}
		if err := g.dk.Remove(ctx, cfg.ContainerName()); err != nil {
			return "", fmt.Errorf("remover container: %w", err)
		}
	}
	if cancel != nil {
		cancel()
	}
	if g.portaria != nil {
		g.portaria.Close(id)
	}
	if _, err := g.st.CloseAllSessions(id, time.Now(), "servidor removido do painel"); err != nil {
		slog.Warn("remover: fechar sessões", "server", id, "error", err)
	}
	if err := g.st.DeleteServer(id); err != nil {
		return "", err
	}

	g.mu.Lock()
	delete(g.servers, id)
	resto := g.order[:0]
	for _, x := range g.order {
		if x != id {
			resto = append(resto, x)
		}
	}
	g.order = resto
	g.mu.Unlock()

	_ = g.st.LogEvent(id, "removed", "cadastro e container apagados; a pasta de dados ficou em "+cfg.DataDir)
	slog.Info("servidor removido", "server", id, "kept_dir", cfg.DataDir)
	g.notify()
	return cfg.DataDir, nil
}

func (g *Manager) EditServer(ctx context.Context, id string, mutate func(*model.Server) error) (model.Server, bool, error) {
	s := g.find(id)
	if s == nil {
		return model.Server{}, false, fmt.Errorf("servidor %q não existe", id)
	}
	s.mu.Lock()
	before := s.cfg
	updated := before
	updated.Env = map[string]string{}
	for k, v := range before.Env {
		updated.Env[k] = v
	}
	updated.Whitelist = append([]string(nil), before.Whitelist...)

	if err := mutate(&updated); err != nil {
		s.mu.Unlock()
		return before, false, err
	}
	if err := updated.Validate(); err != nil {
		s.mu.Unlock()
		return before, false, err
	}
	s.mu.Unlock()

	if updated.GamePort != before.GamePort && updated.GamePort != 0 {
		other, err := g.st.PortInUse(updated.GamePort, id)
		if err != nil {
			return before, false, err
		}
		if other != "" {
			return before, false, &PortTakenError{Port: updated.GamePort, ServerID: other, ServerName: g.nameOf(other)}
		}
	}
	if err := g.st.SaveServer(updated); err != nil {
		return before, false, err
	}
	s.mu.Lock()
	s.cfg = updated
	s.mu.Unlock()

	if !updated.Demo.Active && !sameList(before.Whitelist, updated.Whitelist) {
		g.applyWhitelistNow(ctx, s, updated)
	}
	if updated.GamePort != before.GamePort && g.portaria != nil && !updated.Demo.Active {
		g.portaria.Close(id)
		g.openPort(s)
	}
	if updated.AlwaysOn && !before.AlwaysOn {
		s.mu.RLock()
		isStopped := s.state == Stopped && s.action == ""
		s.mu.RUnlock()
		if isStopped && !updated.Demo.Active {
			g.StartServer(ctx, id, "marcado como sempre ligado")
		}
	}

	needsRecreate := updated.Image != before.Image ||
		updated.Memory != before.Memory ||
		!sameMap(before.Env, updated.Env)

	if change := describeChange(before, updated); change != noChange {
		_ = g.st.LogEvent(id, "edited", change)
	}
	g.notify()
	return updated, needsRecreate, nil
}

func (g *Manager) applyWhitelistNow(ctx context.Context, s *serverState, cfg model.Server) {
	s.mu.RLock()
	state, ip, drv := s.state, s.ip, s.drv
	s.mu.RUnlock()
	if state != Running || ip == "" || drv == nil {
		return
	}
	if err := drv.ApplyWhitelist(ctx, ip, cfg); err != nil {
		slog.Warn("não consegui aplicar a whitelist no servidor no ar", "server", cfg.ID, "error", err)
		_ = g.st.LogEvent(cfg.ID, "warning", "whitelist salva, mas não aplicou no servidor no ar: "+err.Error())
		return
	}
	slog.Info("whitelist aplicada no servidor no ar", "server", cfg.ID, "names", cfg.Whitelist)
}

func (g *Manager) RconPassword(id string) (string, bool) {
	s := g.find(id)
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.RconPassword, true
}

func (g *Manager) Logs(ctx context.Context, id string, lines int) ([]string, error) {
	s := g.find(id)
	if s == nil {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if s.cfg.Demo.Active {
		return demoLogLines(s.cfg), nil
	}
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	return g.dk.Logs(ctx, s.cfg.ContainerName(), lines)
}

func (g *Manager) setAction(s *serverState, a string) {
	s.mu.Lock()
	s.action = a
	s.mu.Unlock()
	g.notify()
}

func (g *Manager) failed(s *serverState, oque string, err error) {
	slog.Error("ação falhou", "server", s.cfg.ID, "action", oque, "error", err)
	s.mu.Lock()
	s.errMsg = oque + ": " + err.Error()
	s.mu.Unlock()
	_ = g.st.LogEvent(s.cfg.ID, "error", oque+": "+err.Error())
	g.notify()
}

func randomPassword() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic("sem aleatoriedade para gerar senha de rcon: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func idFromName(name string) string {
	var sb strings.Builder
	previous := '-'
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			previous = r
		case r == 'á' || r == 'à' || r == 'ã' || r == 'â':
			sb.WriteRune('a')
			previous = 'a'
		case r == 'é' || r == 'ê':
			sb.WriteRune('e')
			previous = 'e'
		case r == 'í':
			sb.WriteRune('i')
			previous = 'i'
		case r == 'ó' || r == 'õ' || r == 'ô':
			sb.WriteRune('o')
			previous = 'o'
		case r == 'ú':
			sb.WriteRune('u')
			previous = 'u'
		case r == 'ç':
			sb.WriteRune('c')
			previous = 'c'
		default:
			if previous != '-' && sb.Len() > 0 {
				sb.WriteRune('-')
				previous = '-'
			}
		}
	}
	id := strings.Trim(sb.String(), "-")
	if len(id) > 31 {
		id = strings.Trim(id[:31], "-")
	}
	return id
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

const noChange = "sem mudança efetiva"

func describeChange(before, after model.Server) string {
	var m []string
	if before.Name != after.Name {
		m = append(m, fmt.Sprintf("nome: %q → %q", before.Name, after.Name))
	}
	if before.Memory != after.Memory {
		m = append(m, fmt.Sprintf("memória: %s → %s", before.Memory, after.Memory))
	}
	if before.IdleMinutes != after.IdleMinutes {
		m = append(m, fmt.Sprintf("inatividade: %d → %d min", before.IdleMinutes, after.IdleMinutes))
	}
	if before.GraceMinutes != after.GraceMinutes {
		m = append(m, fmt.Sprintf("carência: %d → %d min", before.GraceMinutes, after.GraceMinutes))
	}
	if before.AlwaysOn != after.AlwaysOn {
		m = append(m, fmt.Sprintf("sempre ligado: %v → %v", before.AlwaysOn, after.AlwaysOn))
	}
	if before.GamePort != after.GamePort {
		m = append(m, fmt.Sprintf("porta: %d → %d", before.GamePort, after.GamePort))
	}
	if !sameList(before.Whitelist, after.Whitelist) {
		m = append(m, fmt.Sprintf("whitelist: [%s] → [%s]",
			strings.Join(before.Whitelist, ", "), strings.Join(after.Whitelist, ", ")))
	}
	if !sameMap(before.Env, after.Env) {
		m = append(m, "variáveis do jogo mudaram")
	}
	if len(m) == 0 {
		return noChange
	}
	return strings.Join(m, "; ")
}

func (g *Manager) RecreateServer(ctx context.Context, id, reason string) error {
	s, err := g.beginAction(id)
	if err != nil {
		return err
	}
	g.setAction(s, "preparing")
	go func() {
		defer s.opMu.Unlock()
		defer g.setAction(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		wasUp := s.state == Running || s.state == Starting
		s.mu.RUnlock()

		n, _ := g.st.CloseAllSessions(id, time.Now(), "container recriado: "+reason)
		if err := g.dk.Recreate(ctx, tpl.Spec(cfg, g.op.Network), stopTimeoutSeconds); err != nil {
			g.failed(s, "recriar", err)
			return
		}
		detail := reason + " — a pasta de dados foi preservada: " + cfg.DataDir
		if n > 0 {
			detail = fmt.Sprintf("%s (%d sessão(ões) fechada(s))", detail, n)
		}
		_ = g.st.LogEvent(id, "recreated", detail)
		slog.Info("container recriado", "server", id, "reason", reason)

		s.mu.Lock()
		s.state = Stopped
		s.ip, s.players, s.memoryMB, s.emptySince = "", nil, 0, nil
		s.mu.Unlock()

		if wasUp {
			g.setAction(s, "")
			s.opMu.Unlock()
			if err := g.StartServer(ctx, id, "voltando depois de recriar o container"); err != nil {
				slog.Error("recriar: religar falhou", "server", id, "error", err)
			}
			s.opMu.Lock()
			return
		}
		g.notify()
	}()
	return nil
}

func (g *Manager) Rcon(ctx context.Context, id, command string) (string, error) {
	s := g.find(id)
	if s == nil {
		return "", fmt.Errorf("servidor %q não existe", id)
	}
	s.mu.RLock()
	cfg, ip, state := s.cfg, s.ip, s.state
	s.mu.RUnlock()
	if state != Running || ip == "" {
		return "", fmt.Errorf("o servidor %q não está no ar", id)
	}
	return rcon.Command(net.JoinHostPort(ip, strconv.Itoa(cfg.RconPort)),
		cfg.RconPassword, command, 10*time.Second)
}
