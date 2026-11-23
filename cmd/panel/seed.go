package main

import (
	"flag"
	"fmt"
	"math/rand"
	"time"

	"painel-jogos/internal/model"
	"painel-jogos/internal/options"
	"painel-jogos/internal/store"
)

const demoPrefix = "demo-"

func seed(args []string) error {
	op := options.Defaults()
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	op.Register(fs)
	demo := fs.Bool("demo", false, "insere os dados de demonstração")
	clear := fs.Bool("clear", false, "apaga só os dados de demonstração")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *demo == *clear {
		return fmt.Errorf("escolha um: --demo para inserir ou --clear para apagar")
	}
	setupLogging(op.Log)

	st, _, err := openStore(op, false)
	if err != nil {
		return err
	}
	defer st.Close()

	if *clear {
		n, err := st.DeleteDemo(demoPrefix)
		if err != nil {
			return err
		}
		fmt.Printf("dados de demonstração apagados: %d linhas (servidores, sessões e eventos)\n", n)
		return nil
	}
	return insertDemo(st)
}

type demoServer struct {
	id            string
	name          string
	template      string
	image         string
	memory        string
	state         string
	uptimeSeconds int
	memoryMB      float64
	port          int
	idleMinutes   int
	alwaysOn      bool
	whitelist     []string
	env           map[string]string
}

var demoServers = []demoServer{
	{
		id: demoPrefix + "mc-galera", name: "Minecraft da Galera",
		template: "minecraft", image: "itzg/minecraft-server:latest",
		memory: "4G", state: "no_ar", uptimeSeconds: 7140, memoryMB: 3180,
		port: 25567, idleMinutes: 15,
		whitelist: []string{"Edu", "Rafa", "Bia", "Léo", "Nina", "Tuca"},
		env: map[string]string{
			"VERSION": "1.21.4", "TYPE": "PAPER", "MAX_PLAYERS": "12",
			"DIFFICULTY": "normal", "MOTD": "Servidor da galera",
		},
	},
	{
		id: demoPrefix + "mc-hardcore", name: "Minecraft Hardcore",
		template: "minecraft", image: "itzg/minecraft-server:latest",
		memory: "3G", state: "subindo", uptimeSeconds: 47, memoryMB: 1240,
		port: 25568, idleMinutes: 10,
		whitelist: []string{"Edu", "Léo"},
		env: map[string]string{
			"VERSION": "1.21.4", "TYPE": "VANILLA", "HARDCORE": "TRUE",
			"DIFFICULTY": "hard", "MAX_PLAYERS": "4",
		},
	},
	{
		id: demoPrefix + "corekeeper", name: "Core Keeper",
		template: "corekeeper", image: "escaped/corekeeper:latest",
		memory: "2G", state: "parado", port: 27015, idleMinutes: 20,
		whitelist: []string{"Edu", "Rafa", "Bia"},
		env:       map[string]string{"WORLD_NAME": "Caverna"},
	},
	{
		id: demoPrefix + "dst", name: "Don't Starve Together",
		template: "dontstarve", image: "jamesits/dst-server:latest",
		memory: "2G", state: "parado", port: 10999, idleMinutes: 30,
		alwaysOn:  false,
		whitelist: []string{"Edu", "Nina", "Tuca", "Bia"},
		env:       map[string]string{"CLUSTER_NAME": "Pântano"},
	},
}

var demoPlayers = []struct {
	name      string
	frequency float64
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

func insertDemo(st *store.Store) error {
	r := rand.New(rand.NewSource(20261122))

	for _, d := range demoServers {
		srv := model.Server{
			ID: d.id, Name: d.name, Template: d.template, Image: d.image,
			DataDir:       "/caminho/de/demonstracao/" + d.id,
			Memory:        d.memory,
			IdleMinutes:   d.idleMinutes,
			GraceMinutes:  5,
			AlwaysOn:      d.alwaysOn,
			GamePort:      d.port,
			RconPort:      25575,
			RconPassword:  "demonstracao",
			WakeOnConnect: d.template == "minecraft",
			Whitelist:     d.whitelist,
			Env:           d.env,
			CreatedAt:     time.Now().AddDate(0, 0, -40),
			Demo: model.Demo{
				Active: true, State: d.state,
				UptimeSeconds: d.uptimeSeconds, MemoryMB: d.memoryMB,
			},
		}
		if err := st.SaveServer(srv); err != nil {
			return fmt.Errorf("servidor de demonstração %s: %w", d.id, err)
		}
	}

	sessions, events := generateHistory(st, r)
	fmt.Printf("dados de demonstração inseridos:\n")
	fmt.Printf("  %d servidores (marcados como demonstração: o controlador não liga container por causa deles)\n", len(demoServers))
	fmt.Printf("  %d jogadores\n", len(demoPlayers))
	fmt.Printf("  %d sessões em 5 semanas\n", sessions)
	fmt.Printf("  %d eventos\n", events)
	fmt.Printf("\nreabra o painel para ver. para apagar: painel semear --limpar\n")
	return nil
}

func generateHistory(st *store.Store, r *rand.Rand) (int, int) {
	nSessions, nEvents := 0, 0
	now := time.Now()

	targets := []string{
		demoPrefix + "mc-galera",
		demoPrefix + "mc-galera",
		demoPrefix + "mc-galera",
		demoPrefix + "mc-hardcore",
		demoPrefix + "corekeeper",
	}

	for day := 34; day >= 0; day-- {
		day2 := now.AddDate(0, 0, -day)
		weekend := day2.Weekday() == time.Saturday || day2.Weekday() == time.Sunday

		for _, j := range demoPlayers {
			chance := j.frequency * 0.35
			if weekend {
				chance = j.frequency * 0.8
			}
			if r.Float64() > chance {
				continue
			}

			var hour int
			switch {
			case weekend && r.Float64() < 0.45:
				hour = 14 + r.Intn(5)
			case weekend:
				hour = 20 + r.Intn(4)
			default:
				hour = 19 + r.Intn(4)
			}
			minute := r.Intn(60)
			joined := time.Date(day2.Year(), day2.Month(), day2.Day(), hour, minute, r.Intn(60), 0, day2.Location())
			if joined.After(now) {
				continue
			}

			var dur time.Duration
			switch dado := r.Float64(); {
			case dado < 0.15:
				dur = time.Duration(3+r.Intn(12)) * time.Minute
			case dado < 0.8:
				dur = time.Duration(40+r.Intn(80)) * time.Minute
			case dado < 0.95:
				dur = time.Duration(150+r.Intn(120)) * time.Minute
			default:
				dur = time.Duration(300+r.Intn(180)) * time.Minute
			}
			left := joined.Add(dur)
			if left.After(now) {
				left = now.Add(-time.Minute)
				if !left.After(joined) {
					continue
				}
			}

			serverID := targets[r.Intn(len(targets))]
			if _, err := st.OpenSession(serverID, j.name, joined); err != nil {
				continue
			}
			reason := "saiu do jogo"
			if r.Float64() < 0.12 {
				reason = "servidor desligado: inatividade"
			}
			if _, err := st.CloseSession(serverID, j.name, left, reason); err == nil {
				nSessions++
			}
			_ = st.LogEvent(serverID, "entrou", j.name)
			_ = st.LogEvent(serverID, "saiu", j.name)
			nEvents += 2
		}
	}

	for _, j := range []string{"Edu", "Rafa", "Bia"} {
		joined := now.Add(-time.Duration(12+r.Intn(70)) * time.Minute)
		if ok, err := st.OpenSession(demoPrefix+"mc-galera", j, joined); err == nil && ok {
			nSessions++
			_ = st.LogEvent(demoPrefix+"mc-galera", "entrou", j)
			nEvents++
		}
	}

	lifecycle := []struct {
		serverID, kind, detail string
		ago                    time.Duration
	}{
		{demoPrefix + "mc-galera", "ligado", "wake-on-connect: login de Rafa (189.40.12.7)", 2 * time.Hour},
		{demoPrefix + "mc-galera", "pronto", "servidor aceitando jogadores", 2*time.Hour - 71*time.Second},
		{demoPrefix + "mc-hardcore", "ligado", "pedido pelo painel", 50 * time.Second},
		{demoPrefix + "corekeeper", "desligado", "inatividade: vazio há 20m3s (limite de 20 min)", 5 * time.Hour},
		{demoPrefix + "mc-galera", "login_recusado", "Herobrine de 45.155.205.233 — fora da whitelist", 3 * time.Hour},
		{demoPrefix + "mc-galera", "login_recusado", "mcbot7 de 194.26.29.84 — fora da whitelist", 9 * time.Hour},
		{demoPrefix + "mc-hardcore", "desligado", "inatividade: vazio há 10m12s (limite de 10 min)", 26 * time.Hour},
		{demoPrefix + "mc-galera", "editado", "whitelist: [Edu, Rafa, Bia, Léo] → [Edu, Rafa, Bia, Léo, Nina, Tuca]", 30 * time.Hour},
		{demoPrefix + "mc-galera", "recriado", "troca de mods — a pasta de dados foi preservada", 3 * 24 * time.Hour},
	}
	for _, e := range lifecycle {
		if err := st.LogEventAt(e.serverID, e.kind, e.detail, now.Add(-e.ago)); err == nil {
			nEvents++
		}
	}
	return nSessions, nEvents
}
