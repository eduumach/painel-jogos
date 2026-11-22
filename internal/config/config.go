// Package config carrega o config.toml do painel.
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/BurntSushi/toml"
)

// Config é o arquivo inteiro.
type Config struct {
	Painel     Painel     `toml:"painel"`
	Servidores []Servidor `toml:"servidor"`
}

// Painel são as opções globais do controlador.
type Painel struct {
	Porta     int    `toml:"porta"`
	SenhaHash string `toml:"senha_hash"`
	Banco     string `toml:"banco"`
	// Rede docker onde o controlador e os servidores de jogo conversam.
	Rede string `toml:"rede"`
	// Intervalos dos laços de fundo, em segundos (0 = padrão).
	IntervaloEstadoSeg      int `toml:"intervalo_estado_seg"`
	IntervaloJogadoresSeg   int `toml:"intervalo_jogadores_seg"`
	IntervaloInatividadeSeg int `toml:"intervalo_inatividade_seg"`
}

// Servidor é um servidor de jogo gerenciado pelo painel.
type Servidor struct {
	ID         string `toml:"id"`
	Nome       string `toml:"nome"`
	Jogo       string `toml:"jogo"`
	Imagem     string `toml:"imagem"`
	PastaDados string `toml:"pasta_dados"`
	Memoria    string `toml:"memoria"`

	// Desliga sozinho depois de tantos minutos vazio.
	MinutosInatividade int `toml:"minutos_inatividade"`
	// Carência depois de ligar: não desliga nesses primeiros minutos, senão
	// o servidor morre antes de o primeiro jogador conseguir entrar.
	MinutosCarencia int  `toml:"minutos_carencia"`
	SempreLigado    bool `toml:"sempre_ligado"`

	// PortaJogo é a porta que o gateway do painel escuta no host.
	// O container do jogo não publica porta nenhuma: todo mundo entra pelo gateway.
	PortaJogo int `toml:"porta_jogo"`

	RconPorta int    `toml:"rcon_porta"`
	RconSenha string `toml:"rcon_senha"`

	// WakeOnConnect liga o servidor quando um jogador tenta entrar.
	WakeOnConnect bool   `toml:"wake_on_connect"`
	MotdDormindo  string `toml:"motd_dormindo"`
	// Segundos que o gateway segura a conexão de login esperando o servidor
	// ficar pronto antes de devolver "tente de novo". Acima de ~25s o cliente
	// do Minecraft derruba a conexão sozinho.
	EsperaLoginSeg int `toml:"espera_login_seg"`

	Env map[string]string `toml:"env"`
}

var reID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// Carregar lê e valida o arquivo, aplicando os padrões.
func Carregar(caminho string) (*Config, error) {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := toml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("toml inválido: %w", err)
	}
	if err := c.aplicarPadroes(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) aplicarPadroes() error {
	if c.Painel.Porta == 0 {
		c.Painel.Porta = 8099
	}
	if c.Painel.Banco == "" {
		c.Painel.Banco = "painel.db"
	}
	if c.Painel.Rede == "" {
		c.Painel.Rede = "painel-jogos"
	}
	if c.Painel.IntervaloEstadoSeg == 0 {
		c.Painel.IntervaloEstadoSeg = 5
	}
	if c.Painel.IntervaloJogadoresSeg == 0 {
		c.Painel.IntervaloJogadoresSeg = 20
	}
	if c.Painel.IntervaloInatividadeSeg == 0 {
		c.Painel.IntervaloInatividadeSeg = 30
	}
	if c.Painel.SenhaHash == "" {
		return errors.New("painel.senha_hash vazio: gere com `painel hash <senha>`")
	}
	if len(c.Servidores) == 0 {
		return errors.New("nenhum bloco [[servidor]] na config")
	}

	vistos := map[string]bool{}
	portas := map[int]string{}
	for i := range c.Servidores {
		s := &c.Servidores[i]
		if !reID.MatchString(s.ID) {
			return fmt.Errorf("servidor %q: id deve ser minúsculo, [a-z0-9-]", s.ID)
		}
		if vistos[s.ID] {
			return fmt.Errorf("servidor %q: id repetido", s.ID)
		}
		vistos[s.ID] = true
		if s.Nome == "" {
			s.Nome = s.ID
		}
		if s.Jogo == "" {
			s.Jogo = "minecraft"
		}
		if s.PastaDados == "" {
			return fmt.Errorf("servidor %q: pasta_dados é obrigatória", s.ID)
		}
		if s.Imagem == "" {
			return fmt.Errorf("servidor %q: imagem é obrigatória", s.ID)
		}
		if s.Memoria == "" {
			s.Memoria = "2G"
		}
		if s.MinutosInatividade == 0 {
			s.MinutosInatividade = 10
		}
		if s.MinutosCarencia == 0 {
			s.MinutosCarencia = 5
		}
		if s.RconPorta == 0 {
			s.RconPorta = 25575
		}
		if s.RconSenha == "" {
			return fmt.Errorf("servidor %q: rcon_senha é obrigatória", s.ID)
		}
		if s.EsperaLoginSeg == 0 {
			s.EsperaLoginSeg = 25
		}
		if s.MotdDormindo == "" {
			s.MotdDormindo = "§b§lDormindo§r §7— entre para ligar o servidor"
		}
		if s.PortaJogo != 0 {
			if outro, ok := portas[s.PortaJogo]; ok {
				return fmt.Errorf("servidores %q e %q querem a mesma porta_jogo %d", outro, s.ID, s.PortaJogo)
			}
			portas[s.PortaJogo] = s.ID
		}
		if s.Env == nil {
			s.Env = map[string]string{}
		}
	}
	return nil
}

// Container é o nome do container docker do servidor.
func (s Servidor) Container() string { return "painel-" + s.ID }

// Inatividade devolve a janela de inatividade como duração.
func (s Servidor) Inatividade() time.Duration {
	return time.Duration(s.MinutosInatividade) * time.Minute
}

// Carencia devolve a carência pós-ligada como duração.
func (s Servidor) Carencia() time.Duration {
	return time.Duration(s.MinutosCarencia) * time.Minute
}
