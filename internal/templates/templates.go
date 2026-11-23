package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/model"
)

//go:embed data/*.toml
var files embed.FS

type Volume struct {
	Source   string `toml:"source"  json:"source"`
	Target   string `toml:"target" json:"target"`
	ReadOnly bool   `toml:"read_only" json:"read_only"`
}

type Field struct {
	Key      string   `toml:"key"       json:"key"`
	Label    string   `toml:"label"      json:"label"`
	Type     string   `toml:"type"        json:"type"`
	Help     string   `toml:"help"       json:"help,omitempty"`
	Default  string   `toml:"default"      json:"default,omitempty"`
	Options  []string `toml:"options"      json:"options,omitempty"`
	Required bool     `toml:"required" json:"required"`
	Min      int      `toml:"min"         json:"min,omitempty"`
	Max      int      `toml:"max"         json:"max,omitempty"`

	Env       string `toml:"env"      json:"env,omitempty"`
	Attribute string `toml:"attribute" json:"attribute,omitempty"`
}

type Template struct {
	ID          string `toml:"id"        json:"id"`
	Name        string `toml:"name"      json:"name"`
	Description string `toml:"description" json:"description"`

	Engine string `toml:"engine" json:"engine"`

	Image         string `toml:"image"         json:"image"`
	InternalPort  int    `toml:"internal_port"  json:"internal_port"`
	SuggestedPort int    `toml:"suggested_port" json:"suggested_port"`
	TTY           bool   `toml:"tty"            json:"tty"`

	PlayerDiscovery []string `toml:"player_discovery" json:"player_discovery"`

	WakeOnConnect   bool `toml:"wake_on_connect"  json:"wake_on_connect"`
	DefaultRconPort int  `toml:"default_rcon_port" json:"default_rcon_port"`

	MemoryPresets []string `toml:"memory_presets" json:"memory_presets"`

	DefaultIdleMinutes  int `toml:"default_idle_minutes" json:"default_idle_minutes"`
	DefaultGraceMinutes int `toml:"default_grace_minutes"    json:"default_grace_minutes"`

	Volumes []Volume          `toml:"volume" json:"volumes"`
	Env     map[string]string `toml:"env"    json:"env"`
	Fields  []Field           `toml:"field"  json:"fields"`
}

var registry map[string]Template

func init() {
	registry = map[string]Template{}
	entries, err := fs.ReadDir(files, "data")
	if err != nil {
		panic("templates: não consegui ler os files embutidos: " + err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		b, err := files.ReadFile(path.Join("data", e.Name()))
		if err != nil {
			panic("templates: " + e.Name() + ": " + err.Error())
		}
		var t Template
		if err := toml.Unmarshal(b, &t); err != nil {
			panic("templates: " + e.Name() + ": toml inválido: " + err.Error())
		}
		if t.ID == "" {
			t.ID = strings.TrimSuffix(e.Name(), ".toml")
		}
		if err := t.validate(); err != nil {
			panic("templates: " + e.Name() + ": " + err.Error())
		}
		registry[t.ID] = t
	}
}

func (t Template) validate() error {
	if t.Name == "" {
		return fmt.Errorf("falta `nome`")
	}
	if t.Engine == "" {
		return fmt.Errorf("falta `motor`")
	}
	if t.Image == "" {
		return fmt.Errorf("falta `imagem`")
	}
	if t.InternalPort == 0 {
		return fmt.Errorf("falta `porta_interna`")
	}
	for _, c := range t.Fields {
		if c.Key == "" {
			return fmt.Errorf("campo sem `chave`")
		}
		switch c.Type {
		case "text", "number", "choice", "bool":
		default:
			return fmt.Errorf("campo %q: tipo %q desconhecido", c.Key, c.Type)
		}
		if c.Env == "" && c.Attribute == "" {
			return fmt.Errorf("campo %q: precisa de `env` ou `attribute`", c.Key)
		}
		if c.Env != "" && c.Attribute != "" {
			return fmt.Errorf("campo %q: use `env` ou `attribute`, não os dois", c.Key)
		}
		if c.Type == "choice" && len(c.Options) == 0 {
			return fmt.Errorf("campo %q: tipo opcao sem `opcoes`", c.Key)
		}
	}
	return nil
}

func All() []Template {
	out := make([]Template, 0, len(registry))
	for _, t := range registry {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func Find(id string) (Template, bool) {
	t, ok := registry[id]
	return t, ok
}

// Apply fills a server from the template plus the user's answers. The fixed
// environment is deliberately NOT copied into the server: it stays in the
// template so a fix there reaches servers that already exist.
func (t Template) Apply(id string, answers map[string]string, dataRoot string) (model.Server, error) {
	s := model.Server{
		ID:            id,
		Template:      t.ID,
		Image:         t.Image,
		DataDir:       path.Join(dataRoot, id),
		GamePort:      t.SuggestedPort,
		RconPort:      t.DefaultRconPort,
		WakeOnConnect: t.WakeOnConnect,
		IdleMinutes:   t.DefaultIdleMinutes,
		GraceMinutes:  t.DefaultGraceMinutes,
		Env:           map[string]string{},
	}

	for _, c := range t.Fields {
		value, provided := answers[c.Key]
		value = strings.TrimSpace(value)
		if value == "" {
			if c.Required && !provided {
				return s, fmt.Errorf("falta o campo %q (%s)", c.Key, c.Label)
			}
			value = c.Default
		}
		if value == "" {
			if c.Required {
				return s, fmt.Errorf("o campo %q (%s) não pode ficar vazio", c.Key, c.Label)
			}
			continue
		}
		if err := validateValue(c, value); err != nil {
			return s, err
		}
		if c.Env != "" {
			s.Env[c.Env] = value
			continue
		}
		if err := applyAttribute(&s, c.Attribute, value); err != nil {
			return s, fmt.Errorf("campo %q: %w", c.Key, err)
		}
	}
	return s, nil
}

func validateValue(c Field, value string) error {
	switch c.Type {
	case "number":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("campo %q (%s): %q não é um número", c.Key, c.Label, value)
		}
		if c.Min != 0 && n < c.Min {
			return fmt.Errorf("campo %q (%s): mínimo é %d", c.Key, c.Label, c.Min)
		}
		if c.Max != 0 && n > c.Max {
			return fmt.Errorf("campo %q (%s): máximo é %d", c.Key, c.Label, c.Max)
		}
	case "choice":
		for _, o := range c.Options {
			if o == value {
				return nil
			}
		}
		return fmt.Errorf("campo %q (%s): %q não está entre as opções (%s)",
			c.Key, c.Label, value, strings.Join(c.Options, ", "))
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("campo %q (%s): use true ou false", c.Key, c.Label)
		}
	}
	return nil
}

func applyAttribute(s *model.Server, attribute, value string) error {
	asInt := func() (int, error) { return strconv.Atoi(value) }
	switch attribute {
	case "name":
		s.Name = value
	case "memory":
		s.Memory = value
	case "sleeping_motd":
		s.SleepingMOTD = value
	case "game_port":
		n, err := asInt()
		if err != nil {
			return err
		}
		s.GamePort = n
	case "idle_minutes":
		n, err := asInt()
		if err != nil {
			return err
		}
		s.IdleMinutes = n
	case "grace_minutes":
		n, err := asInt()
		if err != nil {
			return err
		}
		s.GraceMinutes = n
	case "always_on":
		s.AlwaysOn = value == "true"
	case "whitelist":
		for _, n := range strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == '\n' || r == ';'
		}) {
			if n = strings.TrimSpace(n); n != "" {
				s.Whitelist = append(s.Whitelist, n)
			}
		}
	default:
		return fmt.Errorf("attribute %q desconhecido", attribute)
	}
	return nil
}

func (t Template) Binds(s model.Server) []string {
	out := make([]string, 0, len(t.Volumes))
	for _, v := range t.Volumes {
		b := t.substitute(s, v.Source) + ":" + v.Target
		if v.ReadOnly {
			b += ":ro"
		}
		out = append(out, b)
	}
	return out
}

func (t Template) substitute(s model.Server, v string) string {
	return strings.NewReplacer(
		"{data_dir}", s.DataDir,
		"{id}", s.ID,
		"{name}", s.Name,
		"{memory}", s.Memory,
		"{rcon_password}", s.RconPassword,
		"{rcon_port}", strconv.Itoa(s.RconPort),
		"{internal_port}", strconv.Itoa(t.InternalPort),
		"{whitelist}", strings.Join(s.Whitelist, ","),
	).Replace(v)
}

func (t Template) Spec(s model.Server, network string) dockersvc.Spec {
	env := map[string]string{}
	for k, v := range t.Env {
		env[k] = t.substitute(s, v)
	}
	for k, v := range s.Env {
		env[k] = t.substitute(s, v)
	}
	return dockersvc.Spec{
		Name:    s.ContainerName(),
		Image:   s.Image,
		Env:     env,
		Binds:   t.Binds(s),
		Network: network,
		Labels: map[string]string{
			"painel-jogos.servidor": s.ID,
			"painel-jogos.template": t.ID,
		},
		TTY: t.TTY,
	}
}
