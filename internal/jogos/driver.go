// Package jogos tem um "motor" por jogo: o pedaço que sabe falar o protocolo
// daquele jogo. O container em si é descrito pelo template (dados), não aqui.
//
// Para acrescentar um jogo:
//   - se ele usa RCON/log como o Minecraft, o trabalho é um arquivo de
//     template novo e um motor pequeno como este;
//   - Core Keeper e Don't Starve entram assim na fase 2.
package jogos

import (
	"context"
	"net"

	"painel-jogos/internal/modelo"
)

// Driver é o motor de um jogo.
type Driver interface {
	// Motor é o identificador usado no campo `motor` do template.
	Motor() string

	// Pronto diz se o servidor já aceita jogador. No Minecraft é o RCON
	// respondendo, que é bem mais confiável que "o container está rodando".
	Pronto(ctx context.Context, ip string, s modelo.Servidor) error

	// Jogadores devolve quem está online e o máximo.
	Jogadores(ctx context.Context, ip string, s modelo.Servidor) (lista []string, max int, err error)

	// ParseLog extrai entrada/saída de jogador de uma linha de log.
	// ok=false quando a linha não diz nada sobre jogador.
	ParseLog(linha string) (jogador string, entrou bool, ok bool)

	// AplicarWhitelist empurra a whitelist para o servidor que já está no ar,
	// sem reiniciar. Pode devolver erro se o jogo não souber fazer isso.
	AplicarWhitelist(ctx context.Context, ip string, s modelo.Servidor) error

	// Protocolo devolve o tratador de wake-on-connect, ou nil se o jogo não
	// tem como acordar sozinho.
	Protocolo() Protocolo
}

// Alvo é a visão que o gateway tem do servidor. Fica aqui (e não no pacote
// gerente) para o motor não precisar conhecer o painel.
type Alvo interface {
	// Pronto diz se o servidor aceita conexão agora.
	Pronto() bool
	// Estado é parado | subindo | no_ar | parando.
	Estado() string
	// Backend é o "ip:porta" do servidor de jogo.
	Backend() string
	// PodeAcordar autoriza (ou não) acordar o servidor por causa desse
	// jogador. Devolve o motivo da recusa quando nega — é o painel que decide,
	// olhando whitelist e carência entre acordadas.
	PodeAcordar(jogador string) (bool, string)
	// Acordar liga o servidor. Não bloqueia.
	Acordar(jogador, motivo string)
	// Recusado registra no histórico uma tentativa de login negada.
	Recusado(jogador, remoto, motivo string)
}

// Protocolo atende uma conexão de cliente do jogo quando o servidor pode
// estar dormindo.
type Protocolo interface {
	Atender(ctx context.Context, c net.Conn, s modelo.Servidor, a Alvo) error
}

var registro = map[string]Driver{}

func registrar(d Driver) { registro[d.Motor()] = d }

// Buscar devolve o motor pelo nome, ou nil.
func Buscar(motor string) Driver { return registro[motor] }

// Motores lista os motores implementados.
func Motores() []string {
	out := make([]string, 0, len(registro))
	for k := range registro {
		out = append(out, k)
	}
	return out
}
