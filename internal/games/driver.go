package games

import (
	"context"
	"net"

	"painel-jogos/internal/model"
)

type Driver interface {
	Engine() string

	Ready(ctx context.Context, ip string, s model.Server) error

	Players(ctx context.Context, ip string, s model.Server) (list []string, max int, err error)

	ParseLog(line string) (player string, joined bool, ok bool)

	ApplyWhitelist(ctx context.Context, ip string, s model.Server) error

	Protocol() Protocol
}

type Target interface {
	Ready() bool
	State() string
	Backend() string
	MayWake(player string) (bool, string)
	Wake(player, reason string)
	Refused(player, remoteIP, reason string)
}

type Protocol interface {
	Serve(ctx context.Context, c net.Conn, s model.Server, a Target) error
}

var registry = map[string]Driver{}

func register(d Driver) { registry[d.Engine()] = d }

func Find(motor string) Driver { return registry[motor] }

func Engines() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	return out
}
