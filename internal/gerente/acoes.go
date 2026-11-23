package gerente

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"painel-jogos/internal/jogos"
	"painel-jogos/internal/modelo"
	"painel-jogos/internal/templates"
)

// Ligar sobe o servidor. Não bloqueia: a tela mostra "subindo…" e o laço de
// estado avisa quando o RCON começar a responder.
func (g *Gerente) Ligar(ctx context.Context, id, motivo string) error {
	s, err := g.paraAcao(id)
	if err != nil {
		return err
	}
	g.marcarAcao(s, "preparando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		s.mu.RUnlock()

		if err := os.MkdirAll(cfg.PastaDados, 0o755); err != nil {
			g.falhou(s, "ligar", fmt.Errorf("criar pasta de dados: %w", err))
			return
		}
		criou, err := g.dk.Garantir(ctx, tpl.Spec(cfg, g.op.Rede))
		if err != nil {
			g.falhou(s, "ligar", err)
			return
		}
		if criou {
			_ = g.st.Evento(id, "container_criado", cfg.Imagem+" em "+cfg.PastaDados)
			slog.Info("container criado", "servidor", id, "imagem", cfg.Imagem)
		}
		g.marcarAcao(s, "ligando")
		if err := g.dk.Ligar(ctx, cfg.Container()); err != nil {
			g.falhou(s, "ligar", err)
			return
		}
		s.mu.Lock()
		s.estado = Subindo
		s.vazioDesde = nil
		s.mu.Unlock()
		_ = g.st.Evento(id, "ligado", motivo)
		slog.Info("servidor ligado", "servidor", id, "motivo", motivo)
		g.atualizarEstado(ctx, s)
		g.notificar()
	}()
	return nil
}

// Parar desliga o servidor, fechando as sessões de quem estava dentro.
func (g *Gerente) Parar(ctx context.Context, id, motivo string) error {
	s, err := g.paraAcao(id)
	if err != nil {
		return err
	}
	g.marcarAcao(s, "parando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		dentro := append([]string(nil), s.jogadores...)
		cont := s.cfg.Container()
		s.mu.RUnlock()

		if err := g.dk.Parar(ctx, cont, gracaStopSeg); err != nil {
			g.falhou(s, "parar", err)
			return
		}
		// Depois do stop ninguém está mais dentro. O log normalmente já
		// fechou as sessões com o "left the game" do shutdown; isto é a rede
		// de segurança para o caso de ele não ter dado tempo.
		n, _ := g.st.FecharTodasSessoes(id, time.Now(), "servidor desligado: "+motivo)
		detalhe := motivo
		if n > 0 {
			detalhe = fmt.Sprintf("%s — %d jogador(es) dentro (%s)", motivo, n, strings.Join(dentro, ", "))
		}
		_ = g.st.Evento(id, "desligado", detalhe)
		slog.Info("servidor desligado", "servidor", id, "motivo", motivo)
		s.mu.Lock()
		s.estado, s.ip, s.jogadores, s.memMB, s.vazioDesde = Parado, "", nil, 0, nil
		s.mu.Unlock()
		g.notificar()
	}()
	return nil
}

// Reiniciar reinicia o servidor.
func (g *Gerente) Reiniciar(ctx context.Context, id, motivo string) error {
	s, err := g.paraAcao(id)
	if err != nil {
		return err
	}
	g.marcarAcao(s, "reiniciando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		s.mu.RUnlock()

		if _, err := g.dk.Garantir(ctx, tpl.Spec(cfg, g.op.Rede)); err != nil {
			g.falhou(s, "reiniciar", err)
			return
		}
		if err := g.dk.Reiniciar(ctx, cfg.Container(), gracaStopSeg); err != nil {
			g.falhou(s, "reiniciar", err)
			return
		}
		n, _ := g.st.FecharTodasSessoes(id, time.Now(), "servidor reiniciado: "+motivo)
		detalhe := motivo
		if n > 0 {
			detalhe = fmt.Sprintf("%s — %d sessão(ões) fechada(s) no reinício", motivo, n)
		}
		_ = g.st.Evento(id, "reiniciado", detalhe)
		slog.Info("servidor reiniciado", "servidor", id, "motivo", motivo)
		s.mu.Lock()
		s.estado = Subindo
		s.vazioDesde = nil
		s.mu.Unlock()
		g.atualizarEstado(ctx, s)
		g.notificar()
	}()
	return nil
}

// paraAcao acha o servidor e trava a operação. Devolve erro se é servidor de
// demonstração ou se já tem outra ação em curso.
func (g *Gerente) paraAcao(id string) (*servidor, error) {
	s := g.buscar(id)
	if s == nil {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if s.cfg.Demo.Ativo {
		return nil, fmt.Errorf("%q é um servidor de demonstração: o painel não liga container por causa dele", id)
	}
	if !s.opMu.TryLock() {
		return nil, fmt.Errorf("já tem uma operação em andamento nesse servidor")
	}
	return s, nil
}

// --------------------------------------------------------- criar e remover

// Criar cadastra um servidor novo a partir de um template e das respostas do
// usuário, já abrindo a escuta da porta de jogo. Não liga o container.
func (g *Gerente) Criar(ctx context.Context, templateID, id string, respostas map[string]string) (modelo.Servidor, error) {
	var zero modelo.Servidor

	tpl, ok := templates.Buscar(templateID)
	if !ok {
		return zero, fmt.Errorf("template %q não existe", templateID)
	}
	if jogos.Buscar(tpl.Motor) == nil {
		return zero, fmt.Errorf("o template %q pede o motor %q, que ainda não está implementado", tpl.ID, tpl.Motor)
	}
	if id == "" {
		id = idDoNome(respostas["nome"])
	}
	if !modelo.IDValido(id) {
		return zero, fmt.Errorf("id %q inválido: use minúsculas, números e hífen", id)
	}
	if g.buscar(id) != nil {
		return zero, fmt.Errorf("já existe um servidor com o id %q", id)
	}

	srv, err := tpl.Aplicar(id, respostas, g.op.PastaDeServidores())
	if err != nil {
		return zero, err
	}
	// Senha de RCON é gerada e guardada no banco: ninguém digita, ninguém vê
	// a não ser que peça.
	srv.RconSenha = senhaAleatoria()
	if err := srv.Validar(); err != nil {
		return zero, err
	}
	if len(srv.Whitelist) == 0 {
		return zero, fmt.Errorf("a whitelist não pode ficar vazia: é ela que decide quem acorda e quem entra no servidor")
	}
	if srv.PortaJogo != 0 {
		if outro, err := g.st.PortaEmUso(srv.PortaJogo, srv.ID); err != nil {
			return zero, err
		} else if outro != "" {
			return zero, fmt.Errorf("a porta %d já é do servidor %q", srv.PortaJogo, outro)
		}
	}

	if err := os.MkdirAll(srv.PastaDados, 0o755); err != nil {
		return zero, fmt.Errorf("criar pasta de dados %s: %w", srv.PastaDados, err)
	}
	if err := g.st.CriarServidor(srv); err != nil {
		return zero, err
	}
	if err := g.registrar(srv); err != nil {
		return zero, err
	}
	s := g.buscar(srv.ID)
	g.abrirPorta(ctx, s)
	g.iniciarVigiaLog(g.ctx, s)

	_ = g.st.Evento(srv.ID, "criado", fmt.Sprintf("do template %q, pasta %s", tpl.ID, srv.PastaDados))
	slog.Info("servidor criado", "servidor", srv.ID, "template", tpl.ID, "pasta", srv.PastaDados)
	g.notificar()
	return srv, nil
}

// Remover apaga o cadastro e o container do servidor.
//
// NUNCA apaga a pasta de dados: mundo de jogo não se apaga por acidente, e o
// painel não tem como saber se aquele mundo é precioso. A pasta fica e o
// caminho dela volta na resposta, para quem quiser apagar na mão.
func (g *Gerente) Remover(ctx context.Context, id string) (string, error) {
	s := g.buscar(id)
	if s == nil {
		return "", fmt.Errorf("servidor %q não existe", id)
	}
	s.mu.RLock()
	cfg := s.cfg
	cancelar := s.cancelarLog
	s.mu.RUnlock()

	if !cfg.Demo.Ativo {
		if err := g.dk.Parar(ctx, cfg.Container(), gracaStopSeg); err != nil {
			slog.Warn("remover: parar container falhou (seguindo)", "servidor", id, "erro", err)
		}
		if err := g.dk.Remover(ctx, cfg.Container()); err != nil {
			return "", fmt.Errorf("remover container: %w", err)
		}
	}
	if cancelar != nil {
		cancelar()
	}
	if g.portaria != nil {
		g.portaria.Fechar(id)
	}
	if _, err := g.st.FecharTodasSessoes(id, time.Now(), "servidor removido do painel"); err != nil {
		slog.Warn("remover: fechar sessões", "servidor", id, "erro", err)
	}
	if err := g.st.RemoverServidor(id); err != nil {
		return "", err
	}

	g.mu.Lock()
	delete(g.srv, id)
	resto := g.ordem[:0]
	for _, x := range g.ordem {
		if x != id {
			resto = append(resto, x)
		}
	}
	g.ordem = resto
	g.mu.Unlock()

	_ = g.st.Evento(id, "removido", "cadastro e container apagados; a pasta de dados ficou em "+cfg.PastaDados)
	slog.Info("servidor removido", "servidor", id, "pasta_mantida", cfg.PastaDados)
	g.notificar()
	return cfg.PastaDados, nil
}

// ------------------------------------------------------------------ ajustes

// Editar troca os ajustes de um servidor. Só mexe no que vier preenchido.
func (g *Gerente) Editar(ctx context.Context, id string, mudar func(*modelo.Servidor) error) (modelo.Servidor, bool, error) {
	s := g.buscar(id)
	if s == nil {
		return modelo.Servidor{}, false, fmt.Errorf("servidor %q não existe", id)
	}
	s.mu.Lock()
	antes := s.cfg
	nova := antes
	// Cópias dos mapas/listas, para o callback não mexer no que está em uso.
	nova.Env = map[string]string{}
	for k, v := range antes.Env {
		nova.Env[k] = v
	}
	nova.Whitelist = append([]string(nil), antes.Whitelist...)

	if err := mudar(&nova); err != nil {
		s.mu.Unlock()
		return antes, false, err
	}
	if err := nova.Validar(); err != nil {
		s.mu.Unlock()
		return antes, false, err
	}
	s.mu.Unlock()

	if nova.PortaJogo != antes.PortaJogo && nova.PortaJogo != 0 {
		if outro, err := g.st.PortaEmUso(nova.PortaJogo, id); err != nil {
			return antes, false, err
		} else if outro != "" {
			return antes, false, fmt.Errorf("a porta %d já é do servidor %q", nova.PortaJogo, outro)
		}
	}
	if err := g.st.SalvarServidor(nova); err != nil {
		return antes, false, err
	}
	s.mu.Lock()
	s.cfg = nova
	s.mu.Unlock()

	// Mudou a whitelist e o servidor está no ar? Aplica sem reiniciar.
	if !nova.Demo.Ativo && !mesmaLista(antes.Whitelist, nova.Whitelist) {
		g.aplicarWhitelistAgora(ctx, s, nova)
	}
	// Mudou a porta: a escuta antiga sai e a nova entra.
	if nova.PortaJogo != antes.PortaJogo && g.portaria != nil && !nova.Demo.Ativo {
		g.portaria.Fechar(id)
		g.abrirPorta(g.ctx, s)
	}
	// Ligou o "sempre ligado" com o servidor no chão? Sobe.
	if nova.SempreLigado && !antes.SempreLigado {
		s.mu.RLock()
		parado := s.estado == Parado && s.acao == ""
		s.mu.RUnlock()
		if parado && !nova.Demo.Ativo {
			g.Ligar(ctx, id, "marcado como sempre ligado")
		}
	}

	// Algumas mudanças só valem no próximo start do container: o painel não
	// finge que aplicou.
	precisaRecriar := nova.Imagem != antes.Imagem ||
		nova.Memoria != antes.Memoria ||
		!mesmoMapa(antes.Env, nova.Env)

	_ = g.st.Evento(id, "editado", descreverMudanca(antes, nova))
	g.notificar()
	return nova, precisaRecriar, nil
}

func (g *Gerente) aplicarWhitelistAgora(ctx context.Context, s *servidor, cfg modelo.Servidor) {
	s.mu.RLock()
	estado, ip, drv := s.estado, s.ip, s.drv
	s.mu.RUnlock()
	if estado != NoAr || ip == "" || drv == nil {
		return
	}
	if err := drv.AplicarWhitelist(ctx, ip, cfg); err != nil {
		slog.Warn("não consegui aplicar a whitelist no servidor no ar", "servidor", cfg.ID, "erro", err)
		_ = g.st.Evento(cfg.ID, "aviso", "whitelist salva, mas não aplicou no servidor no ar: "+err.Error())
		return
	}
	slog.Info("whitelist aplicada no servidor no ar", "servidor", cfg.ID, "nomes", cfg.Whitelist)
}

// RconSenha devolve a senha de RCON. Só a tela de configurações pede, quando
// o usuário clica em "ver".
func (g *Gerente) RconSenha(id string) (string, bool) {
	s := g.buscar(id)
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.RconSenha, true
}

// Logs devolve as últimas linhas do container.
func (g *Gerente) Logs(ctx context.Context, id string, linhas int) ([]string, error) {
	s := g.buscar(id)
	if s == nil {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if s.cfg.Demo.Ativo {
		return linhasDemo(s.cfg), nil
	}
	if linhas <= 0 || linhas > 2000 {
		linhas = 200
	}
	return g.dk.Logs(ctx, s.cfg.Container(), linhas)
}

func (g *Gerente) marcarAcao(s *servidor, a string) {
	s.mu.Lock()
	s.acao = a
	s.mu.Unlock()
	g.notificar()
}

func (g *Gerente) falhou(s *servidor, oque string, err error) {
	slog.Error("ação falhou", "servidor", s.cfg.ID, "acao", oque, "erro", err)
	s.mu.Lock()
	s.erro = oque + ": " + err.Error()
	s.mu.Unlock()
	_ = g.st.Evento(s.cfg.ID, "erro", oque+": "+err.Error())
	g.notificar()
}

// ------------------------------------------------------------------ ajuda

func senhaAleatoria() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic("sem aleatoriedade para gerar senha de rcon: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// idDoNome transforma "Minecraft da Galera" em "minecraft-da-galera".
func idDoNome(nome string) string {
	var sb strings.Builder
	anterior := '-'
	for _, r := range strings.ToLower(strings.TrimSpace(nome)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			anterior = r
		case r == 'á' || r == 'à' || r == 'ã' || r == 'â':
			sb.WriteRune('a')
			anterior = 'a'
		case r == 'é' || r == 'ê':
			sb.WriteRune('e')
			anterior = 'e'
		case r == 'í':
			sb.WriteRune('i')
			anterior = 'i'
		case r == 'ó' || r == 'õ' || r == 'ô':
			sb.WriteRune('o')
			anterior = 'o'
		case r == 'ú':
			sb.WriteRune('u')
			anterior = 'u'
		case r == 'ç':
			sb.WriteRune('c')
			anterior = 'c'
		default:
			if anterior != '-' && sb.Len() > 0 {
				sb.WriteRune('-')
				anterior = '-'
			}
		}
	}
	id := strings.Trim(sb.String(), "-")
	if len(id) > 31 {
		id = strings.Trim(id[:31], "-")
	}
	return id
}

func mesmaLista(a, b []string) bool {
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

func mesmoMapa(a, b map[string]string) bool {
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

func descreverMudanca(antes, depois modelo.Servidor) string {
	var m []string
	if antes.Nome != depois.Nome {
		m = append(m, fmt.Sprintf("nome: %q → %q", antes.Nome, depois.Nome))
	}
	if antes.Memoria != depois.Memoria {
		m = append(m, fmt.Sprintf("memória: %s → %s", antes.Memoria, depois.Memoria))
	}
	if antes.MinutosInatividade != depois.MinutosInatividade {
		m = append(m, fmt.Sprintf("inatividade: %d → %d min", antes.MinutosInatividade, depois.MinutosInatividade))
	}
	if antes.MinutosCarencia != depois.MinutosCarencia {
		m = append(m, fmt.Sprintf("carência: %d → %d min", antes.MinutosCarencia, depois.MinutosCarencia))
	}
	if antes.SempreLigado != depois.SempreLigado {
		m = append(m, fmt.Sprintf("sempre ligado: %v → %v", antes.SempreLigado, depois.SempreLigado))
	}
	if antes.PortaJogo != depois.PortaJogo {
		m = append(m, fmt.Sprintf("porta: %d → %d", antes.PortaJogo, depois.PortaJogo))
	}
	if !mesmaLista(antes.Whitelist, depois.Whitelist) {
		m = append(m, fmt.Sprintf("whitelist: [%s] → [%s]",
			strings.Join(antes.Whitelist, ", "), strings.Join(depois.Whitelist, ", ")))
	}
	if !mesmoMapa(antes.Env, depois.Env) {
		m = append(m, "variáveis do jogo mudaram")
	}
	if len(m) == 0 {
		return "sem mudança efetiva"
	}
	return strings.Join(m, "; ")
}

// Recriar destrói e recria o container do servidor, mantendo a pasta de dados
// (o mundo) e o histórico de sessões. É o que aplica mudança de variável de
// ambiente: versão do jogo, loader, mods.
func (g *Gerente) Recriar(ctx context.Context, id, motivo string) error {
	s, err := g.paraAcao(id)
	if err != nil {
		return err
	}
	g.marcarAcao(s, "preparando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		cfg, tpl := s.cfg, s.tpl
		estavaNoAr := s.estado == NoAr || s.estado == Subindo
		s.mu.RUnlock()

		n, _ := g.st.FecharTodasSessoes(id, time.Now(), "container recriado: "+motivo)
		if err := g.dk.Recriar(ctx, tpl.Spec(cfg, g.op.Rede), gracaStopSeg); err != nil {
			g.falhou(s, "recriar", err)
			return
		}
		detalhe := motivo + " — a pasta de dados foi preservada: " + cfg.PastaDados
		if n > 0 {
			detalhe = fmt.Sprintf("%s (%d sessão(ões) fechada(s))", detalhe, n)
		}
		_ = g.st.Evento(id, "recriado", detalhe)
		slog.Info("container recriado", "servidor", id, "motivo", motivo)

		s.mu.Lock()
		s.estado = Parado
		s.ip, s.jogadores, s.memMB, s.vazioDesde = "", nil, 0, nil
		s.mu.Unlock()

		// Estava no ar antes: volta a subir, para a troca ser transparente.
		if estavaNoAr {
			g.marcarAcao(s, "")
			s.opMu.Unlock()
			if err := g.Ligar(ctx, id, "voltando depois de recriar o container"); err != nil {
				slog.Error("recriar: religar falhou", "servidor", id, "erro", err)
			}
			s.opMu.Lock() // o defer vai destravar
			return
		}
		g.notificar()
	}()
	return nil
}
