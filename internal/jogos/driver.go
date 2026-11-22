// Package jogos tem um driver por jogo. O resto do painel não sabe nada de
// Minecraft: pede tudo ao driver. Core Keeper e Don't Starve entram aqui
// depois, implementando a mesma interface.
package jogos

import (
	"context"
	"net"

	"painel-jogos/internal/config"
	"painel-jogos/internal/dockersvc"
)

// Driver é o que o painel precisa saber sobre um jogo.
type Driver interface {
	// Jogo é o identificador usado no campo `jogo` da config.
	Jogo() string

	// Spec monta o container do servidor.
	Spec(s config.Servidor, rede string) dockersvc.Spec

	// PortaInterna é a porta do jogo dentro do container.
	PortaInterna() int

	// Pronto diz se o servidor já aceita jogador (no Minecraft: o RCON
	// responde). `ip` é o endereço do container.
	Pronto(ctx context.Context, ip string, s config.Servidor) error

	// Jogadores devolve quem está online e o máximo.
	Jogadores(ctx context.Context, ip string, s config.Servidor) (lista []string, max int, err error)

	// ParseLog extrai entrada/saída de jogador de uma linha de log.
	// ok=false quando a linha não diz nada sobre jogador.
	ParseLog(linha string) (jogador string, entrou bool, ok bool)

	// Protocolo devolve o tratador de wake-on-connect, ou nil se o jogo não
	// tem como acordar sozinho.
	Protocolo() Protocolo
}

// Alvo é a visão que o gateway tem do servidor. Fica aqui (e não no pacote
// gerente) para o driver não precisar conhecer o painel.
type Alvo interface {
	// Pronto diz se o servidor aceita conexão agora.
	Pronto() bool
	// Estado é parado | subindo | no_ar | parando.
	Estado() string
	// Backend é o "ip:porta" do servidor de jogo.
	Backend() string
	// Acordar liga o servidor. Não bloqueia.
	Acordar(motivo string)
}

// Protocolo atende uma conexão de cliente do jogo quando o servidor pode
// estar dormindo.
type Protocolo interface {
	Atender(ctx context.Context, c net.Conn, s config.Servidor, a Alvo) error
}

var registro = map[string]Driver{}

func registrar(d Driver) { registro[d.Jogo()] = d }

// Buscar devolve o driver do jogo, ou nil.
func Buscar(jogo string) Driver { return registro[jogo] }

// Suportados lista os jogos com driver.
func Suportados() []string {
	out := make([]string, 0, len(registro))
	for k := range registro {
		out = append(out, k)
	}
	return out
}
