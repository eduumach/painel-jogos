// Package gerente é o cérebro do painel: mantém o estado real de cada
// servidor, abre e fecha sessões de jogador, e desliga o que está vazio.
package gerente

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"painel-jogos/internal/config"
	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/jogos"
	"painel-jogos/internal/store"
)

// Estados possíveis de um servidor.
const (
	Parado  = "parado"
	Subindo = "subindo"
	NoAr    = "no_ar"
	Parando = "parando"
)

// grace do docker stop: Minecraft precisa de tempo para gravar o mundo.
const gracaStopSeg = 90

type servidor struct {
	cfg config.Servidor
	drv jogos.Driver

	// opMu serializa ligar/parar/reiniciar do mesmo servidor.
	opMu sync.Mutex

	mu           sync.RWMutex
	existe       bool
	estado       string
	acao         string // "", "preparando", "ligando", "parando", "reiniciando"
	ip           string
	iniciadoEm   time.Time
	memMB        float64
	jogadores    []string
	maxJogadores int
	sempreLigado bool
	vazioDesde   *time.Time
	erro         string
}

// Gerente coordena tudo.
type Gerente struct {
	cfg *config.Config
	st  *store.Store
	dk  *dockersvc.Cliente

	srv   map[string]*servidor
	ordem []string

	muAss      sync.Mutex
	assinantes map[chan struct{}]struct{}
}

// Novo monta o gerente a partir da config.
func Novo(cfg *config.Config, st *store.Store, dk *dockersvc.Cliente) (*Gerente, error) {
	g := &Gerente{
		cfg:        cfg,
		st:         st,
		dk:         dk,
		srv:        map[string]*servidor{},
		assinantes: map[chan struct{}]struct{}{},
	}
	for _, sc := range cfg.Servidores {
		drv := jogos.Buscar(sc.Jogo)
		if drv == nil {
			return nil, fmt.Errorf("servidor %q: jogo %q não tem driver (tem: %v)",
				sc.ID, sc.Jogo, jogos.Suportados())
		}
		if err := st.RegistrarServidor(sc.ID, sc.Nome, sc.Jogo, sc.SempreLigado); err != nil {
			return nil, err
		}
		sl, err := st.SempreLigado(sc.ID)
		if err != nil {
			return nil, err
		}
		g.srv[sc.ID] = &servidor{cfg: sc, drv: drv, estado: Parado, sempreLigado: sl}
		g.ordem = append(g.ordem, sc.ID)
	}
	return g, nil
}

// Iniciar reconcilia o estado e sobe os laços de fundo.
func (g *Gerente) Iniciar(ctx context.Context) {
	if err := g.dk.GarantirRede(ctx, g.cfg.Painel.Rede); err != nil {
		slog.Error("não consegui garantir a rede docker", "rede", g.cfg.Painel.Rede, "erro", err)
	}
	g.reconciliar(ctx)

	go g.laco(ctx, time.Duration(g.cfg.Painel.IntervaloEstadoSeg)*time.Second, g.passoEstado)
	go g.laco(ctx, time.Duration(g.cfg.Painel.IntervaloJogadoresSeg)*time.Second, g.passoJogadores)
	go g.laco(ctx, time.Duration(g.cfg.Painel.IntervaloInatividadeSeg)*time.Second, g.passoInatividade)
	for _, id := range g.ordem {
		go g.vigiarLogs(ctx, g.srv[id])
	}
}

func (g *Gerente) laco(ctx context.Context, cada time.Duration, passo func(context.Context)) {
	t := time.NewTicker(cada)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			passo(ctx)
		}
	}
}

// ------------------------------------------------------------ reconciliação

// reconciliar arruma o banco na subida do controlador. Sem isso, um restart do
// painel com gente dentro deixaria sessões abertas para sempre.
func (g *Gerente) reconciliar(ctx context.Context) {
	for _, id := range g.ordem {
		s := g.srv[id]
		est, err := g.dk.Inspecionar(ctx, s.cfg.Container())
		if err != nil {
			slog.Error("reconciliação: inspecionar falhou", "servidor", id, "erro", err)
			continue
		}
		pronto := false
		if est.Rodando && est.IP != "" {
			pronto = s.drv.Pronto(ctx, est.IP, s.cfg) == nil
		}

		switch {
		case pronto:
			// Servidor no ar: a lista do RCON é a verdade. Abre sessão de quem
			// está dentro e fecha a de quem já saiu enquanto estávamos fora.
			lista, max, err := s.drv.Jogadores(ctx, est.IP, s.cfg)
			if err != nil {
				slog.Error("reconciliação: list falhou", "servidor", id, "erro", err)
				continue
			}
			abertas, _ := g.aplicarLista(s, lista, time.Now(), "reconciliação: não estava mais no servidor")
			s.mu.Lock()
			s.estado, s.ip, s.iniciadoEm, s.existe = NoAr, est.IP, est.IniciadoEm, true
			s.jogadores, s.maxJogadores = lista, max
			s.mu.Unlock()
			slog.Info("reconciliado: servidor no ar", "servidor", id, "jogadores", lista, "sessoes_fechadas", abertas)

		default:
			// Desligado ou ainda subindo: não pode ter ninguém dentro.
			n, err := g.st.FecharTodasSessoes(id, time.Now(), "reconciliação: controlador reiniciou")
			if err != nil {
				slog.Error("reconciliação: fechar sessões", "servidor", id, "erro", err)
			}
			if n > 0 {
				_ = g.st.Evento(id, "reconciliacao", fmt.Sprintf("%d sessão(ões) aberta(s) fechada(s) na subida do controlador", n))
				slog.Info("reconciliado: sessões penduradas fechadas", "servidor", id, "n", n)
			}
			s.mu.Lock()
			s.existe = est.Existe
			s.ip, s.iniciadoEm = est.IP, est.IniciadoEm
			if est.Rodando {
				s.estado = Subindo
			} else {
				s.estado = Parado
			}
			s.mu.Unlock()
		}

		// "Sempre ligado" que está no chão sobe de novo.
		s.mu.RLock()
		precisaSubir := s.sempreLigado && s.estado == Parado
		s.mu.RUnlock()
		if precisaSubir {
			g.Ligar(ctx, id, "marcado como sempre ligado")
		}
	}
	g.notificar()
}

// aplicarLista casa a lista de jogadores do RCON com as sessões abertas no
// banco. É idempotente e autocorretiva: é ela que conserta qualquer sessão que
// tenha ficado torta.
func (g *Gerente) aplicarLista(s *servidor, lista []string, em time.Time, motivoFim string) (fechadas int, abertas int) {
	dentro := map[string]bool{}
	for _, p := range lista {
		dentro[p] = true
	}
	jaAbertas, err := g.st.JogadoresAbertos(s.cfg.ID)
	if err != nil {
		slog.Error("aplicarLista: ler sessões abertas", "servidor", s.cfg.ID, "erro", err)
		return
	}
	temSessao := map[string]bool{}
	for _, p := range jaAbertas {
		temSessao[p] = true
		if !dentro[p] {
			if ok, err := g.st.FecharSessao(s.cfg.ID, p, em, motivoFim); err == nil && ok {
				fechadas++
				_ = g.st.Evento(s.cfg.ID, "saiu", p+" (via RCON)")
			}
		}
	}
	for _, p := range lista {
		if !temSessao[p] {
			if ok, err := g.st.AbrirSessao(s.cfg.ID, p, em); err == nil && ok {
				abertas++
				_ = g.st.Evento(s.cfg.ID, "entrou", p+" (via RCON)")
			}
		}
	}
	return
}

// ------------------------------------------------------------------- laços

// passoEstado lê o estado real de cada container no Docker. É o laço rápido:
// é ele que faz "subindo…" virar "no ar" assim que o RCON responde.
func (g *Gerente) passoEstado(ctx context.Context) {
	for _, id := range g.ordem {
		g.atualizarEstado(ctx, g.srv[id])
	}
	g.notificar()
}

func (g *Gerente) atualizarEstado(ctx context.Context, s *servidor) {
	est, err := g.dk.Inspecionar(ctx, s.cfg.Container())
	if err != nil {
		s.mu.Lock()
		s.erro = "docker: " + err.Error()
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	anterior := s.estado
	acao := s.acao
	s.existe = est.Existe
	s.erro = ""

	switch {
	case !est.Rodando:
		s.estado = Parado
		if acao == "ligando" || acao == "preparando" {
			s.estado = Subindo // ainda estamos no meio de ligar
		}
		s.ip = ""
		s.jogadores = nil
		s.memMB = 0
	case acao == "parando":
		s.estado = Parando
		s.ip = est.IP
	default:
		s.ip = est.IP
		s.iniciadoEm = est.IniciadoEm
		if anterior == NoAr {
			s.estado = NoAr
		} else {
			s.estado = Subindo
		}
	}
	estadoAgora := s.estado
	ip := s.ip
	s.mu.Unlock()

	// Enquanto está subindo, testa a cada passo se já dá para entrar.
	if estadoAgora == Subindo && est.Rodando && ip != "" && acao != "parando" {
		if err := s.drv.Pronto(ctx, ip, s.cfg); err == nil {
			s.mu.Lock()
			s.estado = NoAr
			s.mu.Unlock()
			_ = g.st.Evento(s.cfg.ID, "pronto", "servidor aceitando jogadores")
			slog.Info("servidor pronto", "servidor", s.cfg.ID)
			g.atualizarJogadores(ctx, s)
		}
	}

	// Caiu com gente dentro? Fecha as sessões.
	if (anterior == NoAr || anterior == Parando) && estadoAgora == Parado {
		motivo := "servidor desligado"
		if acao == "" {
			motivo = "servidor caiu ou foi desligado por fora do painel"
		}
		if n, err := g.st.FecharTodasSessoes(s.cfg.ID, time.Now(), motivo); err == nil && n > 0 {
			_ = g.st.Evento(s.cfg.ID, "sessoes_fechadas", fmt.Sprintf("%d jogador(es) estava(m) dentro: %s", n, motivo))
		}
		s.mu.Lock()
		s.vazioDesde = nil
		s.mu.Unlock()
	}
}

// passoJogadores pergunta ao jogo quem está online (no Minecraft: RCON `list`)
// e mede a RAM do container.
func (g *Gerente) passoJogadores(ctx context.Context) {
	for _, id := range g.ordem {
		s := g.srv[id]
		s.mu.RLock()
		estado := s.estado
		s.mu.RUnlock()
		if estado == NoAr {
			g.atualizarJogadores(ctx, s)
		}
		if estado == NoAr || estado == Subindo || estado == Parando {
			if mb, err := g.dk.MemoriaMB(ctx, s.cfg.Container()); err == nil {
				s.mu.Lock()
				s.memMB = mb
				s.mu.Unlock()
			}
		}
	}
	g.notificar()
}

func (g *Gerente) atualizarJogadores(ctx context.Context, s *servidor) {
	s.mu.RLock()
	ip := s.ip
	s.mu.RUnlock()
	if ip == "" {
		return
	}
	lista, max, err := s.drv.Jogadores(ctx, ip, s.cfg)
	if err != nil {
		// RCON deu erro: o servidor pode ter acabado de cair. Não mexemos nas
		// sessões por causa de um erro de leitura; o passoEstado resolve.
		slog.Debug("list falhou", "servidor", s.cfg.ID, "erro", err)
		return
	}
	g.aplicarLista(s, lista, time.Now(), "saída detectada pelo RCON")
	s.mu.Lock()
	s.jogadores, s.maxJogadores = lista, max
	s.mu.Unlock()
}

// passoInatividade desliga o que está vazio demais tempo.
func (g *Gerente) passoInatividade(ctx context.Context) {
	agora := time.Now()
	for _, id := range g.ordem {
		s := g.srv[id]

		s.mu.RLock()
		estado, acao, sempre := s.estado, s.acao, s.sempreLigado
		nJog := len(s.jogadores)
		iniciado, vazioDesde := s.iniciadoEm, s.vazioDesde
		s.mu.RUnlock()

		if sempre {
			if estado == Parado && acao == "" {
				g.Ligar(ctx, id, "marcado como sempre ligado")
			}
			g.zerarVazio(s)
			continue
		}
		if acao != "" || estado != NoAr {
			if estado != NoAr {
				g.zerarVazio(s)
			}
			continue
		}
		if nJog > 0 {
			g.zerarVazio(s)
			continue
		}
		// Carência: não desligar nos primeiros minutos depois de ligar, senão
		// o servidor morre antes de o primeiro jogador conseguir entrar.
		if idade := agora.Sub(iniciado); idade < s.cfg.Carencia() {
			continue
		}
		if vazioDesde == nil {
			// Primeira vez que vemos vazio. Se o último jogador saiu antes
			// disso (ex.: o controlador acabou de reiniciar), conta de lá.
			inicio := agora
			if t, ok, _ := g.st.UltimaSaida(id); ok && t.After(iniciado) && t.Before(agora) {
				inicio = t
			}
			s.mu.Lock()
			s.vazioDesde = &inicio
			s.mu.Unlock()
			vazioDesde = &inicio
		}
		vazioHa := agora.Sub(*vazioDesde)
		if vazioHa >= s.cfg.Inatividade() {
			detalhe := fmt.Sprintf("vazio há %s (limite de %d min)", vazioHa.Round(time.Second), s.cfg.MinutosInatividade)
			slog.Info("desligando por inatividade", "servidor", id, "vazio_ha", vazioHa.Round(time.Second))
			go g.Parar(context.WithoutCancel(ctx), id, "inatividade: "+detalhe)
		}
	}
}

func (g *Gerente) zerarVazio(s *servidor) {
	s.mu.Lock()
	s.vazioDesde = nil
	s.mu.Unlock()
}

// vigiarLogs segue o log do container e transforma "joined/left the game" em
// sessões. É o log que dá o horário exato; o RCON é a rede de segurança.
func (g *Gerente) vigiarLogs(ctx context.Context, s *servidor) {
	for ctx.Err() == nil {
		s.mu.RLock()
		rodando := s.estado == Subindo || s.estado == NoAr || s.estado == Parando
		s.mu.RUnlock()
		if !rodando {
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		if err := g.seguirUmaVez(ctx, s); err != nil && ctx.Err() == nil {
			slog.Debug("log do container terminou", "servidor", s.cfg.ID, "erro", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (g *Gerente) seguirUmaVez(ctx context.Context, s *servidor) error {
	r, err := g.dk.SeguirLogs(ctx, s.cfg.Container(), time.Now())
	if err != nil {
		return err
	}
	defer r.Close()

	sc := novoScanner(r)
	for sc.Scan() {
		linha := sc.Text()
		jog, entrou, ok := s.drv.ParseLog(linha)
		if !ok {
			continue
		}
		agora := time.Now()
		if entrou {
			if novo, err := g.st.AbrirSessao(s.cfg.ID, jog, agora); err == nil && novo {
				_ = g.st.Evento(s.cfg.ID, "entrou", jog)
				slog.Info("jogador entrou", "servidor", s.cfg.ID, "jogador", jog)
			}
			g.zerarVazio(s)
		} else {
			if fechou, err := g.st.FecharSessao(s.cfg.ID, jog, agora, "saiu do jogo"); err == nil && fechou {
				_ = g.st.Evento(s.cfg.ID, "saiu", jog)
				slog.Info("jogador saiu", "servidor", s.cfg.ID, "jogador", jog)
			}
		}
		// Atualiza a lista na hora para a tela não mentir até o próximo RCON.
		s.mu.RLock()
		ip := s.ip
		s.mu.RUnlock()
		if ip != "" {
			if lista, max, err := s.drv.Jogadores(ctx, ip, s.cfg); err == nil {
				s.mu.Lock()
				s.jogadores, s.maxJogadores = lista, max
				s.mu.Unlock()
			}
		}
		g.notificar()
	}
	return sc.Err()
}

// ------------------------------------------------------------------- ações

// Ligar sobe o servidor. Não bloqueia: a tela mostra "subindo…" e o laço de
// estado avisa quando o RCON começar a responder.
func (g *Gerente) Ligar(ctx context.Context, id, motivo string) error {
	s, ok := g.srv[id]
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if !s.opMu.TryLock() {
		return fmt.Errorf("já tem uma operação em andamento nesse servidor")
	}
	g.marcarAcao(s, "preparando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		spec := s.drv.Spec(s.cfg, g.cfg.Painel.Rede)
		criou, err := g.dk.Garantir(ctx, spec)
		if err != nil {
			g.falhou(s, "ligar", err)
			return
		}
		if criou {
			_ = g.st.Evento(id, "container_criado", spec.Imagem+" em "+s.cfg.PastaDados)
			slog.Info("container criado", "servidor", id, "imagem", spec.Imagem)
		}
		g.marcarAcao(s, "ligando")
		if err := g.dk.Ligar(ctx, s.cfg.Container()); err != nil {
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
	s, ok := g.srv[id]
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if !s.opMu.TryLock() {
		return fmt.Errorf("já tem uma operação em andamento nesse servidor")
	}
	g.marcarAcao(s, "parando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		s.mu.RLock()
		dentro := append([]string(nil), s.jogadores...)
		s.mu.RUnlock()

		if err := g.dk.Parar(ctx, s.cfg.Container(), gracaStopSeg); err != nil {
			g.falhou(s, "parar", err)
			return
		}
		// Depois do stop ninguém está mais dentro. O log normalmente já
		// fechou as sessões com o "left the game" do shutdown; isto é a rede
		// de segurança para o caso de ele não ter dado tempo.
		n, _ := g.st.FecharTodasSessoes(id, time.Now(), "servidor desligado: "+motivo)
		detalhe := motivo
		if n > 0 {
			detalhe = fmt.Sprintf("%s — %d jogador(es) dentro (%v)", motivo, n, dentro)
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
	s, ok := g.srv[id]
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if !s.opMu.TryLock() {
		return fmt.Errorf("já tem uma operação em andamento nesse servidor")
	}
	g.marcarAcao(s, "reiniciando")
	go func() {
		defer s.opMu.Unlock()
		defer g.marcarAcao(s, "")
		ctx := context.WithoutCancel(ctx)

		if _, err := g.dk.Garantir(ctx, s.drv.Spec(s.cfg, g.cfg.Painel.Rede)); err != nil {
			g.falhou(s, "reiniciar", err)
			return
		}
		if err := g.dk.Reiniciar(ctx, s.cfg.Container(), gracaStopSeg); err != nil {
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

// DefinirSempreLigado marca/desmarca o servidor como "sempre ligado".
func (g *Gerente) DefinirSempreLigado(ctx context.Context, id string, v bool) error {
	s, ok := g.srv[id]
	if !ok {
		return fmt.Errorf("servidor %q não existe", id)
	}
	if err := g.st.DefinirSempreLigado(id, v); err != nil {
		return err
	}
	s.mu.Lock()
	s.sempreLigado = v
	estado := s.estado
	s.mu.Unlock()
	rotulo := "desmarcado"
	if v {
		rotulo = "marcado"
	}
	_ = g.st.Evento(id, "sempre_ligado", rotulo)
	if v && estado == Parado {
		g.Ligar(ctx, id, "marcado como sempre ligado")
	}
	g.notificar()
	return nil
}

// Logs devolve as últimas linhas do container.
func (g *Gerente) Logs(ctx context.Context, id string, linhas int) ([]string, error) {
	s, ok := g.srv[id]
	if !ok {
		return nil, fmt.Errorf("servidor %q não existe", id)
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

// ------------------------------------------------------------------- visão

// VisaoServidor é o retrato de um servidor para a API.
type VisaoServidor struct {
	ID           string   `json:"id"`
	Nome         string   `json:"nome"`
	Jogo         string   `json:"jogo"`
	Estado       string   `json:"estado"`
	Acao         string   `json:"acao"`
	Erro         string   `json:"erro,omitempty"`
	Existe       bool     `json:"container_existe"`
	UptimeSeg    int64    `json:"uptime_seg"`
	MemMB        float64  `json:"mem_mb"`
	Jogadores    []string `json:"jogadores"`
	MaxJogadores int      `json:"max_jogadores"`
	SempreLigado bool     `json:"sempre_ligado"`
	VazioHaSeg   int64    `json:"vazio_ha_seg"`

	MinutosInatividade int    `json:"minutos_inatividade"`
	MinutosCarencia    int    `json:"minutos_carencia"`
	PortaJogo          int    `json:"porta_jogo"`
	WakeOnConnect      bool   `json:"wake_on_connect"`
	Imagem             string `json:"imagem"`
	PastaDados         string `json:"pasta_dados"`
	Memoria            string `json:"memoria"`
}

// Visao devolve o retrato de todos os servidores, na ordem da config.
func (g *Gerente) Visao() []VisaoServidor {
	out := make([]VisaoServidor, 0, len(g.ordem))
	for _, id := range g.ordem {
		if v, ok := g.VisaoDe(id); ok {
			out = append(out, v)
		}
	}
	return out
}

// VisaoDe devolve o retrato de um servidor.
func (g *Gerente) VisaoDe(id string) (VisaoServidor, bool) {
	s, ok := g.srv[id]
	if !ok {
		return VisaoServidor{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	v := VisaoServidor{
		ID: s.cfg.ID, Nome: s.cfg.Nome, Jogo: s.cfg.Jogo,
		Estado: s.estado, Acao: s.acao, Erro: s.erro, Existe: s.existe,
		MemMB: arredondar(s.memMB), Jogadores: s.jogadores, MaxJogadores: s.maxJogadores,
		SempreLigado:       s.sempreLigado,
		MinutosInatividade: s.cfg.MinutosInatividade,
		MinutosCarencia:    s.cfg.MinutosCarencia,
		PortaJogo:          s.cfg.PortaJogo,
		WakeOnConnect:      s.cfg.WakeOnConnect,
		Imagem:             s.cfg.Imagem,
		PastaDados:         s.cfg.PastaDados,
		Memoria:            s.cfg.Memoria,
	}
	if v.Jogadores == nil {
		v.Jogadores = []string{}
	}
	if (s.estado == NoAr || s.estado == Subindo) && !s.iniciadoEm.IsZero() {
		v.UptimeSeg = int64(time.Since(s.iniciadoEm).Seconds())
	}
	if s.vazioDesde != nil {
		v.VazioHaSeg = int64(time.Since(*s.vazioDesde).Seconds())
	}
	return v, true
}

// Config devolve a config de um servidor (usada pelo gateway).
func (g *Gerente) Config(id string) (config.Servidor, bool) {
	s, ok := g.srv[id]
	if !ok {
		return config.Servidor{}, false
	}
	return s.cfg, true
}

// IDs devolve os ids dos servidores na ordem da config.
func (g *Gerente) IDs() []string { return append([]string(nil), g.ordem...) }

// Driver devolve o driver do servidor.
func (g *Gerente) Driver(id string) jogos.Driver {
	if s, ok := g.srv[id]; ok {
		return s.drv
	}
	return nil
}

// ----------------------------------------------------- alvo para o gateway

type alvo struct {
	g *Gerente
	s *servidor
}

// Alvo devolve a visão que o gateway tem do servidor.
func (g *Gerente) Alvo(id string) jogos.Alvo {
	s, ok := g.srv[id]
	if !ok {
		return nil
	}
	return alvo{g: g, s: s}
}

func (a alvo) Estado() string {
	a.s.mu.RLock()
	defer a.s.mu.RUnlock()
	return a.s.estado
}

func (a alvo) Pronto() bool { return a.Estado() == NoAr }

func (a alvo) Backend() string {
	a.s.mu.RLock()
	ip := a.s.ip
	a.s.mu.RUnlock()
	if ip == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", ip, a.s.drv.PortaInterna())
}

func (a alvo) Acordar(motivo string) {
	a.s.mu.RLock()
	estado, acao := a.s.estado, a.s.acao
	a.s.mu.RUnlock()
	if estado != Parado || acao != "" {
		return // já está subindo
	}
	_ = a.g.st.Evento(a.s.cfg.ID, "wake_on_connect", motivo)
	_ = a.g.Ligar(context.Background(), a.s.cfg.ID, motivo)
}

// --------------------------------------------------------------- avisos SSE

// Assinar devolve um canal que recebe um aviso a cada mudança de estado, e a
// função de cancelar a assinatura.
func (g *Gerente) Assinar() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	g.muAss.Lock()
	g.assinantes[ch] = struct{}{}
	g.muAss.Unlock()
	return ch, func() {
		g.muAss.Lock()
		delete(g.assinantes, ch)
		g.muAss.Unlock()
	}
}

func (g *Gerente) notificar() {
	g.muAss.Lock()
	defer g.muAss.Unlock()
	for ch := range g.assinantes {
		select {
		case ch <- struct{}{}:
		default: // assinante lento já tem um aviso pendente
		}
	}
}

// Store expõe o banco para a camada web.
func (g *Gerente) Store() *store.Store { return g.st }

// Docker expõe o cliente docker.
func (g *Gerente) Docker() *dockersvc.Cliente { return g.dk }

func arredondar(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// OrdenarNomes ordena uma lista de nomes, ignorando maiúsculas.
func OrdenarNomes(n []string) {
	sort.Slice(n, func(i, j int) bool { return n[i] < n[j] })
}
