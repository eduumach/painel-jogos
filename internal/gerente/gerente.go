// Package gerente é o cérebro do painel: mantém o estado real de cada
// servidor, abre e fecha sessões de jogador, decide quem pode acordar o
// servidor e desliga o que está vazio.
package gerente

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/jogos"
	"painel-jogos/internal/modelo"
	"painel-jogos/internal/opcoes"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

// Estados possíveis de um servidor.
const (
	Parado  = "parado"
	Subindo = "subindo"
	NoAr    = "no_ar"
	Parando = "parando"
)

// gracaStopSeg é quanto tempo o docker espera o jogo salvar antes do
// SIGKILL. Tem que ser maior que o STOP_DURATION do template, senão o docker
// mata a JVM no meio do save — que é como se corrompe um mundo.
const gracaStopSeg = 300

// Intervalos dos laços de fundo. Não são configuráveis de propósito: são
// detalhe de implementação, não decisão de quem usa o painel.
const (
	intervaloEstado      = 5 * time.Second
	intervaloJogadores   = 20 * time.Second
	intervaloInatividade = 30 * time.Second
	// esperaEntreWakes limita quantas vezes o gateway aceita acordar o mesmo
	// servidor. A porta do jogo fica aberta para a internet, então isso é o
	// que impede alguém de ficar insistindo e queimar o dragon.
	esperaEntreWakes = 2 * time.Minute
)

// Portaria é quem abre e fecha as escutas das portas de jogo. O gateway
// implementa isso; a interface mora aqui para o gerente poder pedir a escuta
// de um servidor criado em tempo de execução sem depender do pacote gateway.
type Portaria interface {
	Abrir(ctx context.Context, id string) error
	Fechar(id string)
}

type servidor struct {
	// opMu serializa ligar/parar/reiniciar do mesmo servidor.
	opMu sync.Mutex

	tpl templates.Template
	drv jogos.Driver

	cancelarLog context.CancelFunc

	mu           sync.RWMutex
	cfg          modelo.Servidor // whitelist e sempre_ligado mudam em tempo de execução
	existe       bool
	estado       string
	acao         string // "", "preparando", "ligando", "parando", "reiniciando"
	ip           string
	iniciadoEm   time.Time
	memMB        float64
	jogadores    []string
	maxJogadores int
	vazioDesde   *time.Time
	ultimoWake   time.Time
	erro         string
}

// Gerente coordena tudo.
type Gerente struct {
	op       opcoes.Opcoes
	st       *store.Store
	dk       *dockersvc.Cliente
	portaria Portaria

	ctx context.Context

	mu    sync.RWMutex
	srv   map[string]*servidor
	ordem []string

	muAss      sync.Mutex
	assinantes map[chan struct{}]struct{}
}

// Novo monta o gerente, carregando os servidores do banco. Os blocos
// [[servidor]] do config.toml são importados como sementes se o id ainda não
// existir no banco.
func Novo(op opcoes.Opcoes, st *store.Store, dk *dockersvc.Cliente) (*Gerente, error) {
	g := &Gerente{
		op:         op,
		st:         st,
		dk:         dk,
		srv:        map[string]*servidor{},
		assinantes: map[chan struct{}]struct{}{},
		ctx:        context.Background(),
	}

	lista, err := st.Servidores()
	if err != nil {
		return nil, err
	}
	for _, srv := range lista {
		if err := g.registrar(srv); err != nil {
			// Um servidor com template desconhecido não derruba o painel:
			// é melhor subir avisando do que não subir.
			slog.Error("servidor ignorado", "servidor", srv.ID, "erro", err)
		}
	}
	return g, nil
}

// registrar coloca um servidor do banco na memória. Não mexe no Docker.
func (g *Gerente) registrar(srv modelo.Servidor) error {
	s := &servidor{cfg: srv, estado: Parado}

	if srv.Demo.Ativo {
		// Servidor de demonstração: existe só para a tela. O controlador
		// nunca encosta no Docker por causa dele.
		s.estado = srv.Demo.Estado
		if s.estado == "" {
			s.estado = Parado
		}
		s.memMB = srv.Demo.MemMB
		s.existe = s.estado != Parado
		if srv.Demo.UptimeSeg > 0 {
			s.iniciadoEm = time.Now().Add(-time.Duration(srv.Demo.UptimeSeg) * time.Second)
		}
	} else {
		tpl, ok := templates.Buscar(srv.Template)
		if !ok {
			return fmt.Errorf("template %q não existe (tem: %v)", srv.Template, nomesTemplates())
		}
		drv := jogos.Buscar(tpl.Motor)
		if drv == nil {
			return fmt.Errorf("template %q pede o motor %q, que não existe (tem: %v)",
				tpl.ID, tpl.Motor, jogos.Motores())
		}
		s.tpl, s.drv = tpl, drv
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if _, repetido := g.srv[srv.ID]; repetido {
		return fmt.Errorf("servidor %q já está registrado", srv.ID)
	}
	g.srv[srv.ID] = s
	g.ordem = append(g.ordem, srv.ID)
	return nil
}

func nomesTemplates() []string {
	var out []string
	for _, t := range templates.Todos() {
		out = append(out, t.ID)
	}
	return out
}

func (g *Gerente) buscar(id string) *servidor {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.srv[id]
}

func (g *Gerente) todos() []*servidor {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]*servidor, 0, len(g.ordem))
	for _, id := range g.ordem {
		if s := g.srv[id]; s != nil {
			out = append(out, s)
		}
	}
	return out
}

// Iniciar reconcilia o estado, abre as portas de jogo e sobe os laços.
func (g *Gerente) Iniciar(ctx context.Context, portaria Portaria) {
	g.ctx = ctx
	g.portaria = portaria

	if err := g.dk.GarantirRede(ctx, g.op.Rede); err != nil {
		slog.Error("não consegui garantir a rede docker", "rede", g.op.Rede, "erro", err)
	}
	g.reconciliar(ctx)

	for _, s := range g.todos() {
		if s.cfg.Demo.Ativo {
			continue
		}
		g.abrirPorta(s)
		g.iniciarVigiaLog(g.ctx, s)
	}

	go g.laco(ctx, intervaloEstado, g.passoEstado)
	go g.laco(ctx, intervaloJogadores, g.passoJogadores)
	go g.laco(ctx, intervaloInatividade, g.passoInatividade)
}

// abrirPorta manda a portaria escutar a porta de jogo do servidor.
//
// Usa sempre o contexto de vida do gerente, nunca o da requisição HTTP: a
// escuta e as conexões dos jogadores precisam viver muito mais que o POST que
// criou o servidor.
func (g *Gerente) abrirPorta(s *servidor) {
	if g.portaria == nil || s.cfg.PortaJogo == 0 {
		return
	}
	if err := g.portaria.Abrir(g.ctx, s.cfg.ID); err != nil {
		slog.Error("não consegui escutar a porta do jogo", "servidor", s.cfg.ID,
			"porta", s.cfg.PortaJogo, "erro", err)
		s.mu.Lock()
		s.erro = fmt.Sprintf("porta %d: %v", s.cfg.PortaJogo, err)
		s.mu.Unlock()
	}
}

func (g *Gerente) iniciarVigiaLog(ctx context.Context, s *servidor) {
	ctxLog, cancelar := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancelarLog = cancelar
	s.mu.Unlock()
	go g.vigiarLogs(ctxLog, s)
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

// reconciliar arruma o banco na subida do controlador. Sem isso, um restart
// do painel com gente dentro deixaria sessões abertas para sempre.
func (g *Gerente) reconciliar(ctx context.Context) {
	for _, s := range g.todos() {
		if s.cfg.Demo.Ativo {
			continue
		}
		id := s.cfg.ID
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
			fechadas, _ := g.aplicarLista(s, lista, time.Now(), "reconciliação: não estava mais no servidor")
			s.mu.Lock()
			s.estado, s.ip, s.iniciadoEm, s.existe = NoAr, est.IP, est.IniciadoEm, true
			s.jogadores, s.maxJogadores = lista, max
			s.mu.Unlock()
			slog.Info("reconciliado: servidor no ar", "servidor", id,
				"jogadores", lista, "sessoes_fechadas", fechadas)

		default:
			// Desligado ou ainda subindo: não pode ter ninguém dentro.
			n, err := g.st.FecharTodasSessoes(id, time.Now(), "reconciliação: controlador reiniciou")
			if err != nil {
				slog.Error("reconciliação: fechar sessões", "servidor", id, "erro", err)
			}
			if n > 0 {
				_ = g.st.Evento(id, "reconciliacao",
					fmt.Sprintf("%d sessão(ões) aberta(s) fechada(s) na subida do controlador", n))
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
		precisaSubir := s.cfg.SempreLigado && s.estado == Parado
		s.mu.RUnlock()
		if precisaSubir {
			g.Ligar(ctx, id, "marcado como sempre ligado")
		}
	}
	g.notificar()
}

// aplicarLista casa a lista de jogadores do RCON com as sessões abertas no
// banco. É idempotente e autocorretiva: é ela que conserta qualquer sessão
// que tenha ficado torta.
func (g *Gerente) aplicarLista(s *servidor, lista []string, em time.Time, motivoFim string) (fechadas, abertas int) {
	id := s.cfg.ID
	dentro := map[string]bool{}
	for _, p := range lista {
		dentro[p] = true
	}
	jaAbertas, err := g.st.JogadoresAbertos(id)
	if err != nil {
		slog.Error("aplicarLista: ler sessões abertas", "servidor", id, "erro", err)
		return
	}
	temSessao := map[string]bool{}
	for _, p := range jaAbertas {
		temSessao[p] = true
		if !dentro[p] {
			if ok, err := g.st.FecharSessao(id, p, em, motivoFim); err == nil && ok {
				fechadas++
				_ = g.st.Evento(id, "saiu", p+" (via RCON)")
			}
		}
	}
	for _, p := range lista {
		if !temSessao[p] {
			if ok, err := g.st.AbrirSessao(id, p, em); err == nil && ok {
				abertas++
				_ = g.st.Evento(id, "entrou", p+" (via RCON)")
			}
		}
	}
	return
}

// -------------------------------------------------------------------- laços

// passoEstado lê o estado real de cada container no Docker. É o laço rápido:
// é ele que faz "subindo…" virar "no ar" assim que o RCON responde.
func (g *Gerente) passoEstado(ctx context.Context) {
	for _, s := range g.todos() {
		if s.cfg.Demo.Ativo {
			g.atualizarDemo(s)
			continue
		}
		g.atualizarEstado(ctx, s)
	}
	g.notificar()
}

// atualizarDemo mantém o cartão de um servidor de demonstração coerente com
// as sessões que estão no banco — sem nunca falar com o Docker. Sem isso o
// cartão mostraria "ninguém" com gente na tela de Jogadores.
func (g *Gerente) atualizarDemo(s *servidor) {
	dentro, err := g.st.JogadoresAbertos(s.cfg.ID)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.estado == NoAr {
		s.jogadores = dentro
	} else {
		s.jogadores = nil
	}
	if s.maxJogadores == 0 {
		if v := s.cfg.Env["MAX_PLAYERS"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				s.maxJogadores = n
			}
		}
	}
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
	cfg := s.cfg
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
		if err := s.drv.Pronto(ctx, ip, cfg); err == nil {
			s.mu.Lock()
			s.estado = NoAr
			s.mu.Unlock()
			_ = g.st.Evento(cfg.ID, "pronto", "servidor aceitando jogadores")
			slog.Info("servidor pronto", "servidor", cfg.ID)
			g.atualizarJogadores(ctx, s)
		}
	}

	// Caiu com gente dentro? Fecha as sessões.
	if (anterior == NoAr || anterior == Parando) && estadoAgora == Parado {
		motivo := "servidor desligado"
		if acao == "" {
			motivo = "servidor caiu ou foi desligado por fora do painel"
		}
		if n, err := g.st.FecharTodasSessoes(cfg.ID, time.Now(), motivo); err == nil && n > 0 {
			_ = g.st.Evento(cfg.ID, "sessoes_fechadas",
				fmt.Sprintf("%d jogador(es) estava(m) dentro: %s", n, motivo))
		}
		s.mu.Lock()
		s.vazioDesde = nil
		s.mu.Unlock()
	}
}

// passoJogadores pergunta ao jogo quem está online (no Minecraft: RCON
// `list`) e mede a RAM do container.
func (g *Gerente) passoJogadores(ctx context.Context) {
	for _, s := range g.todos() {
		if s.cfg.Demo.Ativo {
			continue
		}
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
	ip, cfg := s.ip, s.cfg
	s.mu.RUnlock()
	if ip == "" {
		return
	}
	lista, max, err := s.drv.Jogadores(ctx, ip, cfg)
	if err != nil {
		// RCON deu erro: o servidor pode ter acabado de cair. Não mexemos nas
		// sessões por causa de um erro de leitura; o passoEstado resolve.
		slog.Debug("list falhou", "servidor", cfg.ID, "erro", err)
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
	for _, s := range g.todos() {
		if s.cfg.Demo.Ativo {
			continue
		}
		id := s.cfg.ID

		s.mu.RLock()
		estado, acao, cfg := s.estado, s.acao, s.cfg
		nJog := len(s.jogadores)
		iniciado, vazioDesde := s.iniciadoEm, s.vazioDesde
		s.mu.RUnlock()

		if cfg.SempreLigado {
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
		if agora.Sub(iniciado) < cfg.Carencia() {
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
		if vazioHa >= cfg.Inatividade() {
			detalhe := fmt.Sprintf("vazio há %s (limite de %d min)",
				vazioHa.Round(time.Second), cfg.MinutosInatividade)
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

	id := s.cfg.ID
	sc := novoScanner(r)
	for sc.Scan() {
		jog, entrou, ok := s.drv.ParseLog(sc.Text())
		if !ok {
			continue
		}
		agora := time.Now()
		if entrou {
			if novo, err := g.st.AbrirSessao(id, jog, agora); err == nil && novo {
				_ = g.st.Evento(id, "entrou", jog)
				slog.Info("jogador entrou", "servidor", id, "jogador", jog)
			}
			g.zerarVazio(s)
		} else {
			if fechou, err := g.st.FecharSessao(id, jog, agora, "saiu do jogo"); err == nil && fechou {
				_ = g.st.Evento(id, "saiu", jog)
				slog.Info("jogador saiu", "servidor", id, "jogador", jog)
			}
		}
		// Atualiza a lista na hora para a tela não mentir até o próximo RCON.
		g.atualizarJogadores(ctx, s)
		g.notificar()
	}
	return sc.Err()
}
