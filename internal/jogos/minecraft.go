package jogos

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"painel-jogos/internal/modelo"
	"painel-jogos/internal/rcon"
)

func init() { registrar(Minecraft{}) }

// Minecraft é o motor do Minecraft Java (imagem itzg/minecraft-server):
// RCON para ler jogadores, log para o horário exato, e wake-on-connect.
type Minecraft struct{}

// Motor implementa Driver.
func (Minecraft) Motor() string { return "minecraft" }

func endereco(ip string, porta int) string {
	return net.JoinHostPort(ip, strconv.Itoa(porta))
}

// Pronto implementa Driver: pronto é o RCON autenticar e responder ao `list`.
func (Minecraft) Pronto(ctx context.Context, ip string, s modelo.Servidor) error {
	if ip == "" {
		return fmt.Errorf("sem ip do container")
	}
	_, err := rcon.Comando(endereco(ip, s.RconPorta), s.RconSenha, "list", 4*time.Second)
	return err
}

var reList = regexp.MustCompile(`There are (\d+) of a max(?:imum)? of (\d+) players online:?\s*(.*)`)

// Jogadores implementa Driver, via RCON `list`.
func (Minecraft) Jogadores(ctx context.Context, ip string, s modelo.Servidor) ([]string, int, error) {
	if ip == "" {
		return nil, 0, fmt.Errorf("sem ip do container")
	}
	saida, err := rcon.Comando(endereco(ip, s.RconPorta), s.RconSenha, "list", 4*time.Second)
	if err != nil {
		return nil, 0, err
	}
	m := reList.FindStringSubmatch(saida)
	if m == nil {
		return nil, 0, fmt.Errorf("resposta de `list` não reconhecida: %q", strings.TrimSpace(saida))
	}
	max, _ := strconv.Atoi(m[2])
	return nomesDaLista(m[3]), max, nil
}

// nomesDaLista separa a parte de nomes da resposta do `list`.
func nomesDaLista(parte string) []string {
	var lista []string
	for _, p := range strings.Split(parte, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// Alguns forks escrevem "Steve (uuid)"; só o nick interessa.
		if i := strings.IndexAny(p, " ("); i > 0 {
			p = p[:i]
		}
		lista = append(lista, p)
	}
	return lista
}

// AplicarWhitelist implementa Driver: atualiza a whitelist do servidor que já
// está no ar, para não precisar reiniciar depois de mexer na lista.
func (Minecraft) AplicarWhitelist(ctx context.Context, ip string, s modelo.Servidor) error {
	if ip == "" {
		return fmt.Errorf("sem ip do container")
	}
	c, err := rcon.Conectar(endereco(ip, s.RconPorta), s.RconSenha, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Fechar()

	atual, err := c.Executar("whitelist list")
	if err != nil {
		return err
	}
	tem := map[string]bool{}
	// Resposta: "There are 2 whitelisted players: Fulano, Ciclano"
	if i := strings.Index(atual, ":"); i >= 0 {
		for _, n := range strings.Split(atual[i+1:], ",") {
			if n = strings.TrimSpace(n); n != "" {
				tem[strings.ToLower(n)] = true
			}
		}
	}
	quer := map[string]bool{}
	for _, n := range s.Whitelist {
		quer[strings.ToLower(n)] = true
		if !tem[strings.ToLower(n)] {
			if _, err := c.Executar("whitelist add " + n); err != nil {
				return err
			}
		}
	}
	for n := range tem {
		if !quer[n] {
			if _, err := c.Executar("whitelist remove " + n); err != nil {
				return err
			}
		}
	}
	if _, err := c.Executar("whitelist on"); err != nil {
		return err
	}
	_, err = c.Executar("whitelist reload")
	return err
}

// O ancoramento em "]: " é de propósito: evita casar com uma mensagem de chat
// tipo "]: <Steve> Alex joined the game".
var reEntrada = regexp.MustCompile(`\]: ([A-Za-z0-9_]{1,16}) (joined|left) the game`)

// ParseLog implementa Driver.
func (Minecraft) ParseLog(linha string) (string, bool, bool) {
	m := reEntrada.FindStringSubmatch(linha)
	if m == nil {
		return "", false, false
	}
	return m[1], m[2] == "joined", true
}

// Protocolo implementa Driver.
func (Minecraft) Protocolo() Protocolo { return protoMinecraft{} }
