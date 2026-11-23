package gerente

import (
	"context"
	"fmt"
	"time"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/jogos"
	"painel-jogos/internal/modelo"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

// VisaoServidor é o retrato de um servidor para a API.
type VisaoServidor struct {
	ID       string `json:"id"`
	Nome     string `json:"nome"`
	Template string `json:"template"`
	Jogo     string `json:"jogo"`

	Estado string `json:"estado"`
	Acao   string `json:"acao"`
	Erro   string `json:"erro,omitempty"`
	Demo   bool   `json:"demo"`

	Existe       bool     `json:"container_existe"`
	UptimeSeg    int64    `json:"uptime_seg"`
	MemMB        float64  `json:"mem_mb"`
	Jogadores    []string `json:"jogadores"`
	MaxJogadores int      `json:"max_jogadores"`
	VazioHaSeg   int64    `json:"vazio_ha_seg"`
	// CarenciaRestanteSeg > 0 quando o servidor acabou de ligar e por isso
	// não pode ser desligado ainda. A tela diz isso em vez de mostrar
	// "vazio há 0s", que pareceria que o cronômetro travou.
	CarenciaRestanteSeg int64 `json:"carencia_restante_seg"`

	SempreLigado       bool     `json:"sempre_ligado"`
	MinutosInatividade int      `json:"minutos_inatividade"`
	MinutosCarencia    int      `json:"minutos_carencia"`
	PortaJogo          int      `json:"porta_jogo"`
	PortaPublicada     bool     `json:"porta_publicada"`
	WakeOnConnect      bool     `json:"wake_on_connect"`
	MotdDormindo       string   `json:"motd_dormindo"`
	Whitelist          []string `json:"whitelist"`

	Imagem     string            `json:"imagem"`
	PastaDados string            `json:"pasta_dados"`
	Memoria    string            `json:"memoria"`
	Env        map[string]string `json:"env"`
	CriadoEm   int64             `json:"criado_em"`
}

// Visao devolve o retrato de todos os servidores.
func (g *Gerente) Visao() []VisaoServidor {
	srvs := g.todos()
	out := make([]VisaoServidor, 0, len(srvs))
	for _, s := range srvs {
		out = append(out, g.visaoDe(s))
	}
	return out
}

// VisaoDe devolve o retrato de um servidor.
func (g *Gerente) VisaoDe(id string) (VisaoServidor, bool) {
	s := g.buscar(id)
	if s == nil {
		return VisaoServidor{}, false
	}
	return g.visaoDe(s), true
}

func (g *Gerente) visaoDe(s *servidor) VisaoServidor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.cfg
	jogo := c.Template
	if tpl, ok := templates.Buscar(c.Template); ok {
		jogo = tpl.Nome
	}
	v := VisaoServidor{
		ID: c.ID, Nome: c.Nome, Template: c.Template, Jogo: jogo,
		Estado: s.estado, Acao: s.acao, Erro: s.erro, Demo: c.Demo.Ativo,
		Existe: s.existe, MemMB: arredondar(s.memMB),
		Jogadores: s.jogadores, MaxJogadores: s.maxJogadores,
		SempreLigado:       c.SempreLigado,
		MinutosInatividade: c.MinutosInatividade,
		MinutosCarencia:    c.MinutosCarencia,
		PortaJogo:          c.PortaJogo,
		PortaPublicada:     c.PortaJogo == 0 || g.op.PortaPublicada(c.PortaJogo),
		WakeOnConnect:      c.WakeOnConnect,
		MotdDormindo:       c.MotdDormindo,
		Whitelist:          c.Whitelist,
		Imagem:             c.Imagem,
		PastaDados:         c.PastaDados,
		Memoria:            c.Memoria,
		Env:                c.Env,
		CriadoEm:           c.CriadoEm.Unix(),
	}
	if v.Jogadores == nil {
		v.Jogadores = []string{}
	}
	if v.Whitelist == nil {
		v.Whitelist = []string{}
	}
	if (s.estado == NoAr || s.estado == Subindo) && !s.iniciadoEm.IsZero() {
		v.UptimeSeg = int64(time.Since(s.iniciadoEm).Seconds())
	}
	if s.vazioDesde != nil {
		v.VazioHaSeg = int64(time.Since(*s.vazioDesde).Seconds())
	}
	if s.estado == NoAr && !c.SempreLigado && !s.iniciadoEm.IsZero() {
		if falta := c.Carencia() - time.Since(s.iniciadoEm); falta > 0 {
			v.CarenciaRestanteSeg = int64(falta.Seconds())
		}
	}
	return v
}

// IDs devolve os ids dos servidores.
func (g *Gerente) IDs() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return append([]string(nil), g.ordem...)
}

// Config devolve a config de um servidor (usada pelo gateway).
func (g *Gerente) Config(id string) (modelo.Servidor, bool) {
	s := g.buscar(id)
	if s == nil {
		return modelo.Servidor{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, true
}

// Protocolo devolve o tratador de wake-on-connect do servidor, ou nil.
func (g *Gerente) Protocolo(id string) jogos.Protocolo {
	s := g.buscar(id)
	if s == nil || s.drv == nil {
		return nil
	}
	return s.drv.Protocolo()
}

// Opcoes devolve as opções de execução.
func (g *Gerente) Opcoes() opcoesLeitura { return opcoesLeitura{g} }

// opcoesLeitura expõe só o que a camada web precisa saber das opções.
type opcoesLeitura struct{ g *Gerente }

func (o opcoesLeitura) Porta() int    { return o.g.op.Porta }
func (o opcoesLeitura) Dados() string { return o.g.op.Dados }
func (o opcoesLeitura) Rede() string  { return o.g.op.Rede }
func (o opcoesLeitura) FaixaPortas() (int, int) {
	return o.g.op.PortaJogoMin, o.g.op.PortaJogoMax
}

// ----------------------------------------------------- alvo para o gateway

type alvo struct {
	g *Gerente
	s *servidor
}

// Alvo devolve a visão que o gateway tem do servidor.
func (g *Gerente) Alvo(id string) jogos.Alvo {
	s := g.buscar(id)
	if s == nil {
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
	ip, tpl := a.s.ip, a.s.tpl
	a.s.mu.RUnlock()
	if ip == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", ip, tpl.PortaInterna)
}

// PodeAcordar é a autorização de acordar o servidor. A porta do jogo fica
// aberta para a internet, então é aqui que se decide quem tem esse poder:
// só quem está na whitelist, e com carência entre uma acordada e outra.
func (a alvo) PodeAcordar(jogador string) (bool, string) {
	a.s.mu.RLock()
	cfg, estado, acao, ultimo := a.s.cfg, a.s.estado, a.s.acao, a.s.ultimoWake
	a.s.mu.RUnlock()

	if len(cfg.Whitelist) == 0 {
		return false, jogos.MotivoWhitelistVazia
	}
	if !cfg.NaWhitelist(jogador) {
		return false, jogos.MotivoForaDaWhitelist
	}
	if estado != Parado || acao != "" {
		// Já está subindo: não é recusa, é só não pedir de novo.
		return true, ""
	}
	if !ultimo.IsZero() && time.Since(ultimo) < esperaEntreWakes {
		return false, jogos.MotivoCarencia
	}
	return true, ""
}

func (a alvo) Acordar(jogador, motivo string) {
	a.s.mu.Lock()
	estado, acao := a.s.estado, a.s.acao
	if estado == Parado && acao == "" {
		a.s.ultimoWake = time.Now()
	}
	id := a.s.cfg.ID
	a.s.mu.Unlock()

	if estado != Parado || acao != "" {
		return // já está subindo
	}
	_ = a.g.st.Evento(id, "wake_on_connect", motivo)
	_ = a.g.Ligar(context.Background(), id, motivo)
}

func (a alvo) Recusado(jogador, remoto, motivo string) {
	a.s.mu.RLock()
	id := a.s.cfg.ID
	a.s.mu.RUnlock()
	_ = a.g.st.Evento(id, "login_recusado",
		fmt.Sprintf("%s de %s — %s", jogador, remoto, motivo))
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

func arredondar(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// linhasDemo devolve um log fingido para os servidores de demonstração, para
// a tela de detalhe não ficar vazia na hora de mostrar o painel.
func linhasDemo(c modelo.Servidor) []string {
	base := time.Now().Add(-8 * time.Minute)
	t := func(d time.Duration) string { return base.Add(d).Format("15:04:05") }
	l := []string{
		fmt.Sprintf("[%s] [main/INFO]: (demonstração) iniciando %s", t(0), c.Nome),
		fmt.Sprintf("[%s] [Server thread/INFO]: Preparing level \"world\"", t(12*time.Second)),
		fmt.Sprintf("[%s] [Server thread/INFO]: RCON running on 0.0.0.0:%d", t(38*time.Second), c.RconPorta),
		fmt.Sprintf("[%s] [Server thread/INFO]: Done (41.2s)! For help, type \"help\"", t(41*time.Second)),
	}
	for i, j := range c.Whitelist {
		if i >= 3 {
			break
		}
		l = append(l, fmt.Sprintf("[%s] [Server thread/INFO]: %s joined the game",
			t(time.Duration(70+i*95)*time.Second), j))
	}
	l = append(l, "", "— este é um servidor de demonstração: o log acima é fictício —")
	return l
}
