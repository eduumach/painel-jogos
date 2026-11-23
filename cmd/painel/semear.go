package main

import (
	"flag"
	"fmt"
	"math/rand"
	"time"

	"painel-jogos/internal/modelo"
	"painel-jogos/internal/opcoes"
	"painel-jogos/internal/store"
)

// prefixoDemo marca tudo que é de demonstração. É o que faz `semear --limpar`
// poder apagar os dados fictícios sem encostar em nada de verdade.
const prefixoDemo = "demo-"

// semear enche (ou limpa) o banco com dados de demonstração, para dar para
// olhar a interface preenchida sem precisar de semanas de uso real.
func semear(args []string) error {
	op := opcoes.Padrao()
	fs := flag.NewFlagSet("semear", flag.ContinueOnError)
	op.Registrar(fs)
	demo := fs.Bool("demo", false, "insere os dados de demonstração")
	limpar := fs.Bool("limpar", false, "apaga só os dados de demonstração")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *demo == *limpar {
		return fmt.Errorf("escolha um: --demo para inserir ou --limpar para apagar")
	}
	configurarLog(op.Log)

	st, _, err := abrir(op, false)
	if err != nil {
		return err
	}
	defer st.Fechar()

	if *limpar {
		n, err := st.ApagarDemo(prefixoDemo)
		if err != nil {
			return err
		}
		fmt.Printf("dados de demonstração apagados: %d linhas (servidores, sessões e eventos)\n", n)
		return nil
	}
	return inserirDemo(st)
}

// servidorDemo descreve um servidor fictício.
type servidorDemo struct {
	id        string
	nome      string
	template  string
	imagem    string
	memoria   string
	estado    string
	uptimeSeg int
	memMB     float64
	porta     int
	inativo   int
	sempre    bool
	whitelist []string
	env       map[string]string
}

var servidoresDemo = []servidorDemo{
	{
		id: prefixoDemo + "mc-galera", nome: "Minecraft da Galera",
		template: "minecraft", imagem: "itzg/minecraft-server:latest",
		memoria: "4G", estado: "no_ar", uptimeSeg: 7140, memMB: 3180,
		porta: 25567, inativo: 15,
		whitelist: []string{"Edu", "Rafa", "Bia", "Léo", "Nina", "Tuca"},
		env: map[string]string{
			"VERSION": "1.21.4", "TYPE": "PAPER", "MAX_PLAYERS": "12",
			"DIFFICULTY": "normal", "MOTD": "Servidor da galera",
		},
	},
	{
		id: prefixoDemo + "mc-hardcore", nome: "Minecraft Hardcore",
		template: "minecraft", imagem: "itzg/minecraft-server:latest",
		memoria: "3G", estado: "subindo", uptimeSeg: 47, memMB: 1240,
		porta: 25568, inativo: 10,
		whitelist: []string{"Edu", "Léo"},
		env: map[string]string{
			"VERSION": "1.21.4", "TYPE": "VANILLA", "HARDCORE": "TRUE",
			"DIFFICULTY": "hard", "MAX_PLAYERS": "4",
		},
	},
	{
		id: prefixoDemo + "corekeeper", nome: "Core Keeper",
		template: "corekeeper", imagem: "escaped/corekeeper:latest",
		memoria: "2G", estado: "parado", porta: 27015, inativo: 20,
		whitelist: []string{"Edu", "Rafa", "Bia"},
		env:       map[string]string{"WORLD_NAME": "Caverna"},
	},
	{
		id: prefixoDemo + "dst", nome: "Don't Starve Together",
		template: "dontstarve", imagem: "jamesits/dst-server:latest",
		memoria: "2G", estado: "parado", porta: 10999, inativo: 30,
		sempre:    false,
		whitelist: []string{"Edu", "Nina", "Tuca", "Bia"},
		env:       map[string]string{"CLUSTER_NAME": "Pântano"},
	},
}

// jogadoresDemo: nomes plausíveis, cada um com um perfil de uso diferente.
var jogadoresDemo = []struct {
	nome string
	// peso de quanto esse jogador joga (0..1)
	assiduidade float64
}{
	{"Edu", 1.0},
	{"Rafa", 0.85},
	{"Bia", 0.7},
	{"Léo", 0.6},
	{"Nina", 0.45},
	{"Tuca", 0.35},
	{"Juca", 0.2},
	{"Mel", 0.15},
}

func inserirDemo(st *store.Store) error {
	// Semente fixa: rodar duas vezes dá o mesmo resultado, o que ajuda a
	// comparar screenshots.
	r := rand.New(rand.NewSource(20261122))

	for _, d := range servidoresDemo {
		srv := modelo.Servidor{
			ID: d.id, Nome: d.nome, Template: d.template, Imagem: d.imagem,
			PastaDados:         "/caminho/de/demonstracao/" + d.id,
			Memoria:            d.memoria,
			MinutosInatividade: d.inativo,
			MinutosCarencia:    5,
			SempreLigado:       d.sempre,
			PortaJogo:          d.porta,
			RconPorta:          25575,
			RconSenha:          "demonstracao",
			WakeOnConnect:      d.template == "minecraft",
			Whitelist:          d.whitelist,
			Env:                d.env,
			CriadoEm:           time.Now().AddDate(0, 0, -40),
			Demo: modelo.Demo{
				Ativo: true, Estado: d.estado,
				UptimeSeg: d.uptimeSeg, MemMB: d.memMB,
			},
		}
		if err := st.SalvarServidor(srv); err != nil {
			return fmt.Errorf("servidor de demonstração %s: %w", d.id, err)
		}
	}

	sessoes, eventos := gerarHistorico(st, r)
	fmt.Printf("dados de demonstração inseridos:\n")
	fmt.Printf("  %d servidores (marcados como demonstração: o controlador não liga container por causa deles)\n", len(servidoresDemo))
	fmt.Printf("  %d jogadores\n", len(jogadoresDemo))
	fmt.Printf("  %d sessões em 5 semanas\n", sessoes)
	fmt.Printf("  %d eventos\n", eventos)
	fmt.Printf("\nreabra o painel para ver. para apagar: painel semear --limpar\n")
	return nil
}

// gerarHistorico cria 5 semanas de sessões com horários realistas: fim de
// semana à noite cheio, manhã de dia útil vazia.
func gerarHistorico(st *store.Store, r *rand.Rand) (int, int) {
	nSessoes, nEventos := 0, 0
	agora := time.Now()

	// Em quais servidores as sessões caem (os dois de Minecraft e o Core
	// Keeper; o DST fica sem histórico de propósito, para a tela mostrar
	// também o caso "nunca ninguém jogou").
	alvos := []string{
		prefixoDemo + "mc-galera",
		prefixoDemo + "mc-galera",
		prefixoDemo + "mc-galera",
		prefixoDemo + "mc-hardcore",
		prefixoDemo + "corekeeper",
	}

	for dia := 34; dia >= 0; dia-- {
		data := agora.AddDate(0, 0, -dia)
		fimDeSemana := data.Weekday() == time.Saturday || data.Weekday() == time.Sunday

		for _, j := range jogadoresDemo {
			// Chance de jogar naquele dia.
			chance := j.assiduidade * 0.35
			if fimDeSemana {
				chance = j.assiduidade * 0.8
			}
			if r.Float64() > chance {
				continue
			}

			// Hora de entrar: fim de semana começa de tarde, dia útil é à noite.
			var hora int
			switch {
			case fimDeSemana && r.Float64() < 0.45:
				hora = 14 + r.Intn(5) // 14h–18h
			case fimDeSemana:
				hora = 20 + r.Intn(4) // 20h–23h
			default:
				hora = 19 + r.Intn(4) // 19h–22h
			}
			minuto := r.Intn(60)
			entrou := time.Date(data.Year(), data.Month(), data.Day(), hora, minuto, r.Intn(60), 0, data.Location())
			if entrou.After(agora) {
				continue
			}

			// Duração: a maioria de 40min a 2h, com sessões curtas e longas.
			var dur time.Duration
			switch dado := r.Float64(); {
			case dado < 0.15:
				dur = time.Duration(3+r.Intn(12)) * time.Minute // deu uma olhada e saiu
			case dado < 0.8:
				dur = time.Duration(40+r.Intn(80)) * time.Minute
			case dado < 0.95:
				dur = time.Duration(150+r.Intn(120)) * time.Minute // maratona
			default:
				dur = time.Duration(300+r.Intn(180)) * time.Minute // virou a noite
			}
			saiu := entrou.Add(dur)
			if saiu.After(agora) {
				saiu = agora.Add(-time.Minute)
				if !saiu.After(entrou) {
					continue
				}
			}

			servidor := alvos[r.Intn(len(alvos))]
			if _, err := st.AbrirSessao(servidor, j.nome, entrou); err != nil {
				continue
			}
			motivo := "saiu do jogo"
			if r.Float64() < 0.12 {
				motivo = "servidor desligado: inatividade"
			}
			if _, err := st.FecharSessao(servidor, j.nome, saiu, motivo); err == nil {
				nSessoes++
			}
			_ = st.Evento(servidor, "entrou", j.nome)
			_ = st.Evento(servidor, "saiu", j.nome)
			nEventos += 2
		}
	}

	// Alguém dentro agora, no servidor que está "no ar".
	for _, j := range []string{"Edu", "Rafa", "Bia"} {
		entrou := agora.Add(-time.Duration(12+r.Intn(70)) * time.Minute)
		if ok, err := st.AbrirSessao(prefixoDemo+"mc-galera", j, entrou); err == nil && ok {
			nSessoes++
			_ = st.Evento(prefixoDemo+"mc-galera", "entrou", j)
			nEventos++
		}
	}

	// Eventos de ciclo de vida, para a tela de Atividade ficar com cara de
	// uso real — inclusive a parte chata: login recusado e auto-desligar.
	ciclo := []struct {
		servidor, tipo, detalhe string
		atras                   time.Duration
	}{
		{prefixoDemo + "mc-galera", "ligado", "wake-on-connect: login de Rafa (189.40.12.7)", 2 * time.Hour},
		{prefixoDemo + "mc-galera", "pronto", "servidor aceitando jogadores", 2*time.Hour - 71*time.Second},
		{prefixoDemo + "mc-hardcore", "ligado", "pedido pelo painel", 50 * time.Second},
		{prefixoDemo + "corekeeper", "desligado", "inatividade: vazio há 20m3s (limite de 20 min)", 5 * time.Hour},
		{prefixoDemo + "mc-galera", "login_recusado", "Herobrine de 45.155.205.233 — fora da whitelist", 3 * time.Hour},
		{prefixoDemo + "mc-galera", "login_recusado", "mcbot7 de 194.26.29.84 — fora da whitelist", 9 * time.Hour},
		{prefixoDemo + "mc-hardcore", "desligado", "inatividade: vazio há 10m12s (limite de 10 min)", 26 * time.Hour},
		{prefixoDemo + "mc-galera", "editado", "whitelist: [Edu, Rafa, Bia, Léo] → [Edu, Rafa, Bia, Léo, Nina, Tuca]", 30 * time.Hour},
		{prefixoDemo + "mc-galera", "recriado", "troca de mods — a pasta de dados foi preservada", 3 * 24 * time.Hour},
	}
	for _, e := range ciclo {
		if err := st.EventoEm(e.servidor, e.tipo, e.detalhe, agora.Add(-e.atras)); err == nil {
			nEventos++
		}
	}
	return nSessoes, nEventos
}
