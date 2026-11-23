// Package opcoes resolve as poucas coisas que não podem morar no banco:
// porta do painel e onde ficam os dados. Vêm de flag ou variável de
// ambiente, com padrão por sistema operacional.
//
// Não existe arquivo de configuração. Todo o resto (senha, servidores,
// whitelist, minutos de inatividade) mora no SQLite e se configura pela tela.
package opcoes

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

// Padroes que valem para qualquer sistema.
const (
	PortaPadrao     = 8099
	RedePadrao      = "painel-jogos"
	PortaJogoMin    = 25565
	PortaJogoMax    = 25570
	NomeBanco       = "painel.db"
	PastaServidores = "servidores"
)

// Opcoes são as opções de execução.
type Opcoes struct {
	Porta int
	// Dados é a pasta base: banco + pastas de dados dos servidores.
	//
	// IMPORTANTE quando o painel roda em container: esta pasta precisa estar
	// montada no MESMO caminho dentro do container, porque quem resolve o
	// caminho de um bind é o daemon do Docker, que vive no host.
	Dados string
	// Rede docker onde o painel e os containers de jogo se falam.
	Rede string
	// Faixa de portas de jogo que o host publica (só para avisar na tela).
	PortaJogoMin int
	PortaJogoMax int
	Log          string
}

// PastaDadosPadrao devolve a pasta de dados do sistema operacional.
func PastaDadosPadrao() string {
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
	if casa, err := os.UserHomeDir(); err == nil && casa != "" {
		return filepath.Join(casa, ".local", "share", "painel-jogos")
	}
	// Último recurso: ao lado do binário.
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "dados")
	}
	return "dados"
}

// Padrao devolve as opções padrão.
func Padrao() Opcoes {
	porta := PortaPadrao
	if v := os.Getenv("PAINEL_PORTA"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			porta = n
		}
	}
	rede := RedePadrao
	if v := os.Getenv("PAINEL_REDE"); v != "" {
		rede = v
	}
	log := "info"
	if v := os.Getenv("PAINEL_LOG"); v != "" {
		log = v
	}
	return Opcoes{
		Porta:        porta,
		Dados:        PastaDadosPadrao(),
		Rede:         rede,
		PortaJogoMin: PortaJogoMin,
		PortaJogoMax: PortaJogoMax,
		Log:          log,
	}
}

// Registrar liga as flags de linha de comando ao conjunto de opções.
func (o *Opcoes) Registrar(fs *flag.FlagSet) {
	fs.IntVar(&o.Porta, "porta", o.Porta, "porta do painel web")
	fs.StringVar(&o.Dados, "dados", o.Dados, "pasta de dados (banco e mundos dos servidores)")
	fs.StringVar(&o.Rede, "rede", o.Rede, "rede docker do painel")
	fs.StringVar(&o.Log, "log", o.Log, "nível de log: debug, info, warn, error")
	fs.IntVar(&o.PortaJogoMin, "porta-jogo-min", o.PortaJogoMin, "primeira porta de jogo publicada no host")
	fs.IntVar(&o.PortaJogoMax, "porta-jogo-max", o.PortaJogoMax, "última porta de jogo publicada no host")
}

// Preparar cria as pastas necessárias.
func (o Opcoes) Preparar() error {
	for _, p := range []string{o.Dados, o.PastaDeServidores()} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("criar %s: %w", p, err)
		}
	}
	return nil
}

// Banco é o caminho do SQLite.
func (o Opcoes) Banco() string { return filepath.Join(o.Dados, NomeBanco) }

// PastaDeServidores é onde moram as pastas de dados dos servidores.
func (o Opcoes) PastaDeServidores() string { return filepath.Join(o.Dados, PastaServidores) }

// PastaDe é a pasta de dados de um servidor.
func (o Opcoes) PastaDe(id string) string { return filepath.Join(o.PastaDeServidores(), id) }

// PortaPublicada diz se a porta de jogo está na faixa publicada no host.
func (o Opcoes) PortaPublicada(porta int) bool {
	return porta >= o.PortaJogoMin && porta <= o.PortaJogoMax
}
