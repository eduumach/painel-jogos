// Package templates lê os templates de jogo, que são DADOS e não código: um
// arquivo TOML por jogo, embutido no binário.
//
// Acrescentar um jogo novo é acrescentar um arquivo aqui. O que ainda precisa
// de Go é o "motor" — o pedaço que sabe falar o protocolo daquele jogo
// (RCON, A2S, acordar ao conectar). Hoje só existe o motor "minecraft"; um
// template que peça outro motor é recusado com mensagem clara, em vez de
// subir um servidor que o painel não sabe acompanhar.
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
	"painel-jogos/internal/modelo"
)

//go:embed dados/*.toml
var arquivos embed.FS

// Volume é um bind do host para dentro do container.
// `{dados}` em Origem é substituído pela pasta do servidor no host.
type Volume struct {
	Origem  string `toml:"origem"  json:"origem"`
	Destino string `toml:"destino" json:"destino"`
	Leitura bool   `toml:"somente_leitura" json:"somente_leitura"`
}

// Campo é uma pergunta que o painel faz a quem está criando o servidor.
type Campo struct {
	Chave       string   `toml:"chave"       json:"chave"`
	Rotulo      string   `toml:"rotulo"      json:"rotulo"`
	Tipo        string   `toml:"tipo"        json:"tipo"` // texto, numero, opcao, booleano
	Ajuda       string   `toml:"ajuda"       json:"ajuda,omitempty"`
	Padrao      string   `toml:"padrao"      json:"padrao,omitempty"`
	Opcoes      []string `toml:"opcoes"      json:"opcoes,omitempty"`
	Obrigatorio bool     `toml:"obrigatorio" json:"obrigatorio"`
	Min         int      `toml:"min"         json:"min,omitempty"`
	Max         int      `toml:"max"         json:"max,omitempty"`

	// Para onde a resposta vai. Exatamente um dos dois:
	//   Env      -> variável de ambiente do container
	//   Atributo -> campo do próprio servidor (nome, memoria, porta_jogo, ...)
	Env      string `toml:"env"      json:"env,omitempty"`
	Atributo string `toml:"atributo" json:"atributo,omitempty"`
}

// Template descreve um jogo: como é o container dele e o que perguntar.
type Template struct {
	ID        string `toml:"id"        json:"id"`
	Nome      string `toml:"nome"      json:"nome"`
	Descricao string `toml:"descricao" json:"descricao"`

	// Motor é o driver Go que sabe falar com este jogo.
	Motor string `toml:"motor" json:"motor"`

	Imagem        string `toml:"imagem"         json:"imagem"`
	PortaInterna  int    `toml:"porta_interna"  json:"porta_interna"`
	PortaSugerida int    `toml:"porta_sugerida" json:"porta_sugerida"`
	TTY           bool   `toml:"tty"            json:"tty"`

	// Como o painel descobre quem está jogando: rcon, log, a2s...
	// É informativo para a tela; quem implementa é o motor.
	DescobertaJogadores []string `toml:"descoberta_jogadores" json:"descoberta_jogadores"`

	WakeOnConnect   bool `toml:"wake_on_connect"  json:"wake_on_connect"`
	RconPortaPadrao int  `toml:"rcon_porta_padrao" json:"rcon_porta_padrao"`

	PresetsMemoria []string `toml:"presets_memoria" json:"presets_memoria"`

	MinutosInatividadePadrao int `toml:"minutos_inatividade_padrao" json:"minutos_inatividade_padrao"`
	MinutosCarenciaPadrao    int `toml:"minutos_carencia_padrao"    json:"minutos_carencia_padrao"`

	Volumes []Volume          `toml:"volume" json:"volumes"`
	Env     map[string]string `toml:"env"    json:"env"`
	Campos  []Campo           `toml:"campo"  json:"campos"`
}

var registro map[string]Template

func init() {
	registro = map[string]Template{}
	entradas, err := fs.ReadDir(arquivos, "dados")
	if err != nil {
		panic("templates: não consegui ler os arquivos embutidos: " + err.Error())
	}
	for _, e := range entradas {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		b, err := arquivos.ReadFile(path.Join("dados", e.Name()))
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
		if err := t.validar(); err != nil {
			panic("templates: " + e.Name() + ": " + err.Error())
		}
		registro[t.ID] = t
	}
}

func (t Template) validar() error {
	if t.Nome == "" {
		return fmt.Errorf("falta `nome`")
	}
	if t.Motor == "" {
		return fmt.Errorf("falta `motor`")
	}
	if t.Imagem == "" {
		return fmt.Errorf("falta `imagem`")
	}
	if t.PortaInterna == 0 {
		return fmt.Errorf("falta `porta_interna`")
	}
	for _, c := range t.Campos {
		if c.Chave == "" {
			return fmt.Errorf("campo sem `chave`")
		}
		switch c.Tipo {
		case "texto", "numero", "opcao", "booleano":
		default:
			return fmt.Errorf("campo %q: tipo %q desconhecido", c.Chave, c.Tipo)
		}
		if c.Env == "" && c.Atributo == "" {
			return fmt.Errorf("campo %q: precisa de `env` ou `atributo`", c.Chave)
		}
		if c.Env != "" && c.Atributo != "" {
			return fmt.Errorf("campo %q: use `env` ou `atributo`, não os dois", c.Chave)
		}
		if c.Tipo == "opcao" && len(c.Opcoes) == 0 {
			return fmt.Errorf("campo %q: tipo opcao sem `opcoes`", c.Chave)
		}
	}
	return nil
}

// Todos devolve os templates, em ordem de nome.
func Todos() []Template {
	out := make([]Template, 0, len(registro))
	for _, t := range registro {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nome < out[j].Nome })
	return out
}

// Buscar devolve um template por id.
func Buscar(id string) (Template, bool) {
	t, ok := registro[id]
	return t, ok
}

// Aplicar monta um servidor a partir do template e das respostas do usuário.
// `raizDados` é a pasta no HOST onde as pastas de dados são criadas.
func (t Template) Aplicar(id string, respostas map[string]string, raizDados string) (modelo.Servidor, error) {
	s := modelo.Servidor{
		ID:                 id,
		Template:           t.ID,
		Imagem:             t.Imagem,
		PastaDados:         path.Join(raizDados, id),
		PortaJogo:          t.PortaSugerida,
		RconPorta:          t.RconPortaPadrao,
		WakeOnConnect:      t.WakeOnConnect,
		MinutosInatividade: t.MinutosInatividadePadrao,
		MinutosCarencia:    t.MinutosCarenciaPadrao,
		// Env guarda SÓ as respostas do usuário. O ambiente fixo do jogo fica
		// no template e é mesclado na hora de montar o container — assim uma
		// correção no template passa a valer para os servidores que já
		// existem, em vez de ficar presa numa cópia no banco.
		Env: map[string]string{},
	}

	for _, c := range t.Campos {
		valor, informado := respostas[c.Chave]
		valor = strings.TrimSpace(valor)
		if valor == "" {
			if c.Obrigatorio && !informado {
				return s, fmt.Errorf("falta o campo %q (%s)", c.Chave, c.Rotulo)
			}
			valor = c.Padrao
		}
		if valor == "" {
			if c.Obrigatorio {
				return s, fmt.Errorf("o campo %q (%s) não pode ficar vazio", c.Chave, c.Rotulo)
			}
			continue
		}
		if err := validarValor(c, valor); err != nil {
			return s, err
		}
		if c.Env != "" {
			s.Env[c.Env] = valor
			continue
		}
		if err := aplicarAtributo(&s, c.Atributo, valor); err != nil {
			return s, fmt.Errorf("campo %q: %w", c.Chave, err)
		}
	}
	return s, nil
}

func validarValor(c Campo, valor string) error {
	switch c.Tipo {
	case "numero":
		n, err := strconv.Atoi(valor)
		if err != nil {
			return fmt.Errorf("campo %q (%s): %q não é um número", c.Chave, c.Rotulo, valor)
		}
		if c.Min != 0 && n < c.Min {
			return fmt.Errorf("campo %q (%s): mínimo é %d", c.Chave, c.Rotulo, c.Min)
		}
		if c.Max != 0 && n > c.Max {
			return fmt.Errorf("campo %q (%s): máximo é %d", c.Chave, c.Rotulo, c.Max)
		}
	case "opcao":
		for _, o := range c.Opcoes {
			if o == valor {
				return nil
			}
		}
		return fmt.Errorf("campo %q (%s): %q não está entre as opções (%s)",
			c.Chave, c.Rotulo, valor, strings.Join(c.Opcoes, ", "))
	case "booleano":
		if valor != "true" && valor != "false" {
			return fmt.Errorf("campo %q (%s): use true ou false", c.Chave, c.Rotulo)
		}
	}
	return nil
}

func aplicarAtributo(s *modelo.Servidor, atributo, valor string) error {
	inteiro := func() (int, error) { return strconv.Atoi(valor) }
	switch atributo {
	case "nome":
		s.Nome = valor
	case "memoria":
		s.Memoria = valor
	case "motd_dormindo":
		s.MotdDormindo = valor
	case "porta_jogo":
		n, err := inteiro()
		if err != nil {
			return err
		}
		s.PortaJogo = n
	case "minutos_inatividade":
		n, err := inteiro()
		if err != nil {
			return err
		}
		s.MinutosInatividade = n
	case "minutos_carencia":
		n, err := inteiro()
		if err != nil {
			return err
		}
		s.MinutosCarencia = n
	case "sempre_ligado":
		s.SempreLigado = valor == "true"
	case "whitelist":
		for _, n := range strings.FieldsFunc(valor, func(r rune) bool {
			return r == ',' || r == '\n' || r == ';'
		}) {
			if n = strings.TrimSpace(n); n != "" {
				s.Whitelist = append(s.Whitelist, n)
			}
		}
	default:
		return fmt.Errorf("atributo %q desconhecido", atributo)
	}
	return nil
}

// Binds monta a lista de binds do docker ("host:container") para um servidor.
func (t Template) Binds(s modelo.Servidor) []string {
	out := make([]string, 0, len(t.Volumes))
	for _, v := range t.Volumes {
		origem := strings.ReplaceAll(v.Origem, "{dados}", s.PastaDados)
		b := origem + ":" + v.Destino
		if v.Leitura {
			b += ":ro"
		}
		out = append(out, b)
	}
	return out
}

// substituir troca os marcadores do template pelos valores do servidor.
// É isso que deixa o container ser descrito em dados: o template diz
// RCON_PASSWORD = "{rcon_senha}" e quem resolve é aqui.
func (t Template) substituir(s modelo.Servidor, v string) string {
	return strings.NewReplacer(
		"{dados}", s.PastaDados,
		"{id}", s.ID,
		"{nome}", s.Nome,
		"{memoria}", s.Memoria,
		"{rcon_senha}", s.RconSenha,
		"{rcon_porta}", strconv.Itoa(s.RconPorta),
		"{porta_interna}", strconv.Itoa(t.PortaInterna),
		"{whitelist}", strings.Join(s.Whitelist, ","),
	).Replace(v)
}

// Spec monta o container do servidor. O painel não sabe nada de Minecraft
// aqui: tudo vem do arquivo de template.
func (t Template) Spec(s modelo.Servidor, rede string) dockersvc.Spec {
	env := map[string]string{}
	for k, v := range t.Env {
		env[k] = t.substituir(s, v)
	}
	// O que o usuário respondeu na criação (ou editou na config) manda.
	for k, v := range s.Env {
		env[k] = t.substituir(s, v)
	}
	return dockersvc.Spec{
		Nome:   s.Container(),
		Imagem: s.Imagem,
		Env:    env,
		Binds:  t.Binds(s),
		Rede:   rede,
		Rotulos: map[string]string{
			"painel-jogos.servidor": s.ID,
			"painel-jogos.template": t.ID,
		},
		TTY: t.TTY,
	}
}
