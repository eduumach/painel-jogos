package games

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"painel-jogos/internal/model"
	"painel-jogos/internal/rcon"
)

func init() { register(Minecraft{}) }

type Minecraft struct{}

func (Minecraft) Engine() string { return "minecraft" }

func address(ip string, port int) string {
	return net.JoinHostPort(ip, strconv.Itoa(port))
}

func (Minecraft) Ready(ctx context.Context, ip string, s model.Server) error {
	if ip == "" {
		return fmt.Errorf("sem ip do container")
	}
	_, err := rcon.Command(address(ip, s.RconPort), s.RconPassword, "list", 4*time.Second)
	return err
}

var reList = regexp.MustCompile(`There are (\d+) of a max(?:imum)? of (\d+) players online:?\s*(.*)`)

func (Minecraft) Players(ctx context.Context, ip string, s model.Server) ([]string, int, error) {
	if ip == "" {
		return nil, 0, fmt.Errorf("sem ip do container")
	}
	output, err := rcon.Command(address(ip, s.RconPort), s.RconPassword, "list", 4*time.Second)
	if err != nil {
		return nil, 0, err
	}
	m := reList.FindStringSubmatch(output)
	if m == nil {
		return nil, 0, fmt.Errorf("resposta de `list` não reconhecida: %q", strings.TrimSpace(output))
	}
	max, _ := strconv.Atoi(m[2])
	return namesFromList(m[3]), max, nil
}

func namesFromList(parte string) []string {
	var list []string
	for _, p := range strings.Split(parte, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if i := strings.IndexAny(p, " ("); i > 0 {
			p = p[:i]
		}
		list = append(list, p)
	}
	return list
}

func (Minecraft) ApplyWhitelist(ctx context.Context, ip string, s model.Server) error {
	if ip == "" {
		return fmt.Errorf("sem ip do container")
	}
	c, err := rcon.Connect(address(ip, s.RconPort), s.RconPassword, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()

	current, err := c.Exec("whitelist list")
	if err != nil {
		return err
	}
	tem := map[string]bool{}
	if i := strings.Index(current, ":"); i >= 0 {
		for _, n := range strings.Split(current[i+1:], ",") {
			if n = strings.TrimSpace(n); n != "" {
				tem[strings.ToLower(n)] = true
			}
		}
	}
	quer := map[string]bool{}
	for _, n := range s.Whitelist {
		quer[strings.ToLower(n)] = true
		if !tem[strings.ToLower(n)] {
			if _, err := c.Exec("whitelist add " + n); err != nil {
				return err
			}
		}
	}
	for n := range tem {
		if !quer[n] {
			if _, err := c.Exec("whitelist remove " + n); err != nil {
				return err
			}
		}
	}
	if _, err := c.Exec("whitelist on"); err != nil {
		return err
	}
	_, err = c.Exec("whitelist reload")
	return err
}

// Anchoring on "]: " is deliberate: it keeps a chat line such as
// "]: <Steve> Alex joined the game" from being read as a real join.
var reJoinLeave = regexp.MustCompile(`\]: ([A-Za-z0-9_]{1,16}) (joined|left) the game`)

func (Minecraft) ParseLog(line string) (string, bool, bool) {
	m := reJoinLeave.FindStringSubmatch(line)
	if m == nil {
		return "", false, false
	}
	return m[1], m[2] == "joined", true
}

func (Minecraft) Protocol() Protocol { return minecraftProtocol{} }
