package jogos

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"painel-jogos/internal/config"
	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/rcon"
)

func init() { registrar(Minecraft{}) }

// Minecraft é o driver da imagem itzg/minecraft-server.
type Minecraft struct{}

// Jogo implementa Driver.
func (Minecraft) Jogo() string { return "minecraft" }

// PortaInterna implementa Driver.
func (Minecraft) PortaInterna() int { return 25565 }

// Spec implementa Driver. O container não publica porta nenhuma: quem escuta
// no host é o gateway do painel, que é o que permite o wake-on-connect.
func (Minecraft) Spec(s config.Servidor, rede string) dockersvc.Spec {
	env := map[string]string{
		"EULA":          "TRUE",
		"MEMORY":        s.Memoria,
		"ENABLE_RCON":   "TRUE",
		"RCON_PASSWORD": s.RconSenha,
		"RCON_PORT":     strconv.Itoa(s.RconPorta),
		"TZ":            "America/Sao_Paulo",
		// Sem isso o itzg para o servidor no SIGTERM mas o docker stop pode
		// cortar antes do save; o painel dá 90s de carência no stop.
		"STOP_SERVER_ANNOUNCE_DELAY": "0",
	}
	// O que vier do config.toml manda.
	for k, v := range s.Env {
		env[k] = v
	}
	return dockersvc.Spec{
		Nome:   s.Container(),
		Imagem: s.Imagem,
		Env:    env,
		Binds:  []string{s.PastaDados + ":/data"},
		Rede:   rede,
		Rotulos: map[string]string{
			"painel-jogos.servidor": s.ID,
			"painel-jogos.jogo":     "minecraft",
		},
		// TTY deixa o log sem multiplexação e permite anexar no console.
		TTY: true,
	}
}

// Pronto implementa Driver: o servidor está pronto quando o RCON autentica e
// responde ao `list`. É o sinal mais confiável de "dá para entrar" — bem
// melhor que "o container está rodando", que fica verdadeiro 30s a vários
// minutos antes de o mundo carregar.
func (Minecraft) Pronto(ctx context.Context, ip string, s config.Servidor) error {
	if ip == "" {
		return fmt.Errorf("sem ip do container")
	}
	_, err := rcon.Comando(net.JoinHostPort(ip, strconv.Itoa(s.RconPorta)), s.RconSenha, "list", 4*time.Second)
	return err
}

var reList = regexp.MustCompile(`There are (\d+) of a max(?:imum)? of (\d+) players online:?\s*(.*)`)

// Jogadores implementa Driver, via RCON `list`.
func (Minecraft) Jogadores(ctx context.Context, ip string, s config.Servidor) ([]string, int, error) {
	if ip == "" {
		return nil, 0, fmt.Errorf("sem ip do container")
	}
	saida, err := rcon.Comando(net.JoinHostPort(ip, strconv.Itoa(s.RconPorta)), s.RconSenha, "list", 4*time.Second)
	if err != nil {
		return nil, 0, err
	}
	m := reList.FindStringSubmatch(saida)
	if m == nil {
		return nil, 0, fmt.Errorf("resposta de `list` não reconhecida: %q", strings.TrimSpace(saida))
	}
	max, _ := strconv.Atoi(m[2])
	var lista []string
	for _, p := range strings.Split(m[3], ",") {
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
	return lista, max, nil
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
