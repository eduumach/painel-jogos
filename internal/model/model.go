package model

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Server struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Template string `json:"template"`

	Image   string `json:"image"`
	DataDir string `json:"data_dir"`
	Memory  string `json:"memory"`

	IdleMinutes  int  `json:"idle_minutes"`
	GraceMinutes int  `json:"grace_minutes"`
	AlwaysOn     bool `json:"always_on"`

	GamePort int `json:"game_port"`

	RconPort     int    `json:"rcon_port"`
	RconPassword string `json:"-"`

	WakeOnConnect    bool   `json:"wake_on_connect"`
	SleepingMOTD     string `json:"sleeping_motd"`
	LoginWaitSeconds int    `json:"login_wait_seconds"`

	Whitelist []string `json:"whitelist"`

	Env map[string]string `json:"env"`

	Demo Demo `json:"demo"`

	CreatedAt time.Time `json:"created_at"`
}

type Demo struct {
	Active        bool    `json:"active"`
	State         string  `json:"state"`
	UptimeSeconds int     `json:"uptime_seconds"`
	MemoryMB      float64 `json:"memory_mb"`
}

func (s Server) InWhitelist(name string) bool {
	for _, n := range s.Whitelist {
		if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

var reID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

func ValidID(id string) bool { return reID.MatchString(id) }

func (s Server) ContainerName() string { return "painel-" + s.ID }

func (s Server) IdleTimeout() time.Duration {
	return time.Duration(s.IdleMinutes) * time.Minute
}

func (s Server) GracePeriod() time.Duration {
	return time.Duration(s.GraceMinutes) * time.Minute
}

// Above ~25s the Minecraft client gives up on its own, so the player would
// see a connection error instead of the "I'm starting up" message.
const MaxLoginWaitSeconds = 25

func (s *Server) Validate() error {
	if !ValidID(s.ID) {
		return fmt.Errorf("id %q inválido: use minúsculas, números e hífen (até 31 caracteres)", s.ID)
	}
	if s.Name == "" {
		s.Name = s.ID
	}
	if s.Template == "" {
		return fmt.Errorf("servidor %q: template é obrigatório", s.ID)
	}
	if s.Image == "" {
		return fmt.Errorf("servidor %q: imagem é obrigatória", s.ID)
	}
	if s.DataDir == "" {
		return fmt.Errorf("servidor %q: pasta de dados é obrigatória", s.ID)
	}
	if s.Memory == "" {
		s.Memory = "2G"
	}
	if s.IdleMinutes <= 0 {
		s.IdleMinutes = 10
	}
	if s.GraceMinutes <= 0 {
		s.GraceMinutes = 5
	}
	if s.LoginWaitSeconds <= 0 || s.LoginWaitSeconds > MaxLoginWaitSeconds {
		s.LoginWaitSeconds = MaxLoginWaitSeconds
	}
	if s.SleepingMOTD == "" {
		s.SleepingMOTD = "§b§lDormindo§r §7— entre para ligar o servidor"
	}
	if s.Env == nil {
		s.Env = map[string]string{}
	}
	s.Whitelist = cleanNames(s.Whitelist)
	return nil
}

func cleanNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		out = append(out, n)
	}
	return out
}
