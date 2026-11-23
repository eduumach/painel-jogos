// Package modelo tem as estruturas que todo o painel compartilha. Fica num
// pacote próprio para o banco, a config, os drivers de jogo e a API falarem
// da mesma coisa sem dependência circular.
package modelo

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Servidor é um servidor de jogo gerenciado pelo painel.
//
// A fonte da verdade é o SQLite: o servidor nasce de um template mais as
// respostas do usuário. O config.toml só cuida da máquina (porta do painel,
// senha, caminho dos dados) e, opcionalmente, de sementes para a primeira
// subida.
type Servidor struct {
	ID       string `toml:"id"       json:"id"`
	Nome     string `toml:"nome"     json:"nome"`
	Template string `toml:"template" json:"template"`

	Imagem     string `toml:"imagem"      json:"imagem"`
	PastaDados string `toml:"pasta_dados" json:"pasta_dados"`
	Memoria    string `toml:"memoria"     json:"memoria"`

	MinutosInatividade int  `toml:"minutos_inatividade" json:"minutos_inatividade"`
	MinutosCarencia    int  `toml:"minutos_carencia"    json:"minutos_carencia"`
	SempreLigado       bool `toml:"sempre_ligado"       json:"sempre_ligado"`

	// PortaJogo é a porta que o gateway do painel escuta no host. O container
	// do jogo não publica porta nenhuma.
	PortaJogo int `toml:"porta_jogo" json:"porta_jogo"`

	RconPorta int    `toml:"rcon_porta" json:"rcon_porta"`
	RconSenha string `toml:"rcon_senha" json:"-"`

	WakeOnConnect  bool   `toml:"wake_on_connect"  json:"wake_on_connect"`
	MotdDormindo   string `toml:"motd_dormindo"    json:"motd_dormindo"`
	EsperaLoginSeg int    `toml:"espera_login_seg" json:"espera_login_seg"`

	// Whitelist é quem pode jogar. Ela faz duas coisas:
	//   1. vai para o whitelist.json do container, então o servidor recusa
	//      quem não é da casa;
	//   2. o gateway só acorda o servidor se o nome do pacote de login
	//      estiver nela. Sem isso, qualquer varredura da internet na 25565
	//      acordaria o servidor e a conta de inatividade viraria piada.
	// Whitelist vazia = ninguém acorda e ninguém entra (de propósito).
	Whitelist []string `toml:"whitelist" json:"whitelist"`

	Env map[string]string `toml:"env" json:"env"`

	// Demo marca um servidor de demonstração: o controlador nunca encosta no
	// Docker por causa dele, só mostra o estado fingido na tela.
	Demo Demo `toml:"-" json:"demo"`

	CriadoEm time.Time `toml:"-" json:"criado_em"`
}

// Demo é o estado fingido de um servidor de demonstração.
type Demo struct {
	Ativo     bool    `json:"ativo"`
	Estado    string  `json:"estado"`
	UptimeSeg int     `json:"uptime_seg"`
	MemMB     float64 `json:"mem_mb"`
}

// NaWhitelist diz se o nome pode entrar. Comparação sem diferenciar
// maiúsculas, porque é assim que o jogador digita.
func (s Servidor) NaWhitelist(nome string) bool {
	for _, n := range s.Whitelist {
		if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(nome)) {
			return true
		}
	}
	return false
}

var reID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// IDValido diz se o id serve como nome de container e de pasta.
func IDValido(id string) bool { return reID.MatchString(id) }

// Container é o nome do container docker do servidor.
func (s Servidor) Container() string { return "painel-" + s.ID }

// Inatividade é a janela de inatividade como duração.
func (s Servidor) Inatividade() time.Duration {
	return time.Duration(s.MinutosInatividade) * time.Minute
}

// Carencia é a carência pós-ligada como duração.
func (s Servidor) Carencia() time.Duration {
	return time.Duration(s.MinutosCarencia) * time.Minute
}

// Validar confere o essencial e aplica padrões. Vale tanto para o que vem do
// banco quanto para o que vem da API.
func (s *Servidor) Validar() error {
	if !IDValido(s.ID) {
		return fmt.Errorf("id %q inválido: use minúsculas, números e hífen (até 31 caracteres)", s.ID)
	}
	if s.Nome == "" {
		s.Nome = s.ID
	}
	if s.Template == "" {
		return fmt.Errorf("servidor %q: template é obrigatório", s.ID)
	}
	if s.Imagem == "" {
		return fmt.Errorf("servidor %q: imagem é obrigatória", s.ID)
	}
	if s.PastaDados == "" {
		return fmt.Errorf("servidor %q: pasta_dados é obrigatória", s.ID)
	}
	if s.Memoria == "" {
		s.Memoria = "2G"
	}
	if s.MinutosInatividade <= 0 {
		s.MinutosInatividade = 10
	}
	if s.MinutosCarencia <= 0 {
		s.MinutosCarencia = 5
	}
	if s.EsperaLoginSeg <= 0 {
		s.EsperaLoginSeg = 25
	}
	if s.EsperaLoginSeg > 25 {
		// Acima disso o cliente do Minecraft desiste sozinho e o jogador vê
		// um erro de conexão em vez da mensagem de "estou ligando".
		s.EsperaLoginSeg = 25
	}
	if s.MotdDormindo == "" {
		s.MotdDormindo = "§b§lDormindo§r §7— entre para ligar o servidor"
	}
	if s.Env == nil {
		s.Env = map[string]string{}
	}
	if s.Whitelist == nil {
		s.Whitelist = []string{}
	}
	// Limpa espaços e repetidos, para a comparação do gateway ser previsível.
	vistos := map[string]bool{}
	limpa := make([]string, 0, len(s.Whitelist))
	for _, n := range s.Whitelist {
		n = strings.TrimSpace(n)
		if n == "" || vistos[strings.ToLower(n)] {
			continue
		}
		vistos[strings.ToLower(n)] = true
		limpa = append(limpa, n)
	}
	s.Whitelist = limpa
	return nil
}
