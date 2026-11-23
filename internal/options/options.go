package options

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

const (
	DefaultPort    = 8099
	DefaultNetwork = "painel-jogos"
	GamePortMin    = 25565
	GamePortMax    = 25570
	DBFileName     = "painel.db"
	ServersDirName = "servidores"
)

// Data must be mounted at the SAME path inside the container when the panel
// itself runs in one: bind paths are resolved by the Docker daemon on the
// host, so the panel has to see the worlds through the host's path.
type Options struct {
	Port        int
	Data        string
	Network     string
	GamePortMin int
	GamePortMax int
	Log         string
}

func DefaultDataDir() string {
	if v := os.Getenv("PAINEL_DADOS"); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "painel-jogos")
		}
	}
	if base := os.Getenv("XDG_DATA_HOME"); base != "" {
		return filepath.Join(base, "painel-jogos")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "painel-jogos")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "dados")
	}
	return "dados"
}

func Defaults() Options {
	port := DefaultPort
	if v := os.Getenv("PAINEL_PORTA"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	network := DefaultNetwork
	if v := os.Getenv("PAINEL_REDE"); v != "" {
		network = v
	}
	log := "info"
	if v := os.Getenv("PAINEL_LOG"); v != "" {
		log = v
	}
	return Options{
		Port:        port,
		Data:        DefaultDataDir(),
		Network:     network,
		GamePortMin: GamePortMin,
		GamePortMax: GamePortMax,
		Log:         log,
	}
}

func (o *Options) Register(fs *flag.FlagSet) {
	fs.IntVar(&o.Port, "port", o.Port, "porta do painel web")
	fs.StringVar(&o.Data, "data", o.Data, "pasta de dados (banco e mundos dos servidores)")
	fs.StringVar(&o.Network, "network", o.Network, "rede docker do painel")
	fs.StringVar(&o.Log, "log", o.Log, "nível de log: debug, info, warn, error")
	fs.IntVar(&o.GamePortMin, "game-port-min", o.GamePortMin, "primeira porta de jogo publicada no host")
	fs.IntVar(&o.GamePortMax, "game-port-max", o.GamePortMax, "última porta de jogo publicada no host")
}

func (o Options) Prepare() error {
	for _, p := range []string{o.Data, o.ServersDir()} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("criar %s: %w", p, err)
		}
	}
	return nil
}

func (o Options) DBPath() string { return filepath.Join(o.Data, DBFileName) }

func (o Options) ServersDir() string { return filepath.Join(o.Data, ServersDirName) }

func (o Options) ServerDir(id string) string { return filepath.Join(o.ServersDir(), id) }

func (o Options) PortPublished(port int) bool {
	return port >= o.GamePortMin && port <= o.GamePortMax
}
