// Package dockersvc conversa com o Docker pelo socket (/var/run/docker.sock)
// usando o SDK oficial. É a única parte do painel que sabe o que é um container.
package dockersvc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

// Cliente é o cliente docker do painel.
type Cliente struct {
	cli *client.Client
}

// Novo abre o cliente docker a partir do ambiente (DOCKER_HOST ou o socket).
func Novo() (*Cliente, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &Cliente{cli: cli}, nil
}

// Fechar fecha o cliente.
func (c *Cliente) Fechar() error { return c.cli.Close() }

// Versao devolve a versão do Docker Server (serve de teste de conectividade).
func (c *Cliente) Versao(ctx context.Context) (string, error) {
	v, err := c.cli.ServerVersion(ctx)
	if err != nil {
		return "", err
	}
	return v.Version, nil
}

// Spec descreve o container de um servidor de jogo. Quem monta é o driver do
// jogo; o painel só executa.
type Spec struct {
	Nome   string
	Imagem string
	Env    map[string]string
	Binds  []string // "host:container"
	Rede   string
	// Comando sobrescreve o entrypoint/cmd da imagem. Vazio = o da imagem,
	// que é o caso de todos os jogos; usado pelos testes.
	Comando []string
	Rotulos map[string]string
	TTY     bool
}

// Estado é o retrato do container num instante.
type Estado struct {
	Existe      bool
	ID          string
	Status      string // created, running, paused, restarting, removing, exited, dead
	Rodando     bool
	IniciadoEm  time.Time
	SaiuEm      time.Time
	CodigoSaida int
	IP          string
	Imagem      string
}

// Inspecionar lê o estado do container; Existe=false se não há container.
func (c *Cliente) Inspecionar(ctx context.Context, nome string) (Estado, error) {
	j, err := c.cli.ContainerInspect(ctx, nome)
	if err != nil {
		if client.IsErrNotFound(err) {
			return Estado{}, nil
		}
		return Estado{}, err
	}
	e := Estado{Existe: true, ID: j.ID}
	if j.State != nil {
		e.Status = j.State.Status
		e.Rodando = j.State.Running
		e.CodigoSaida = j.State.ExitCode
		if t, err := time.Parse(time.RFC3339Nano, j.State.StartedAt); err == nil {
			e.IniciadoEm = t
		}
		if t, err := time.Parse(time.RFC3339Nano, j.State.FinishedAt); err == nil {
			e.SaiuEm = t
		}
	}
	if j.Config != nil {
		e.Imagem = j.Config.Image
	}
	if j.NetworkSettings != nil {
		// Pegamos o IP na rede do painel; é por ele que o gateway e o RCON
		// chegam no servidor, e ele funciona tanto de dentro de um container
		// na mesma bridge quanto do host.
		for _, n := range j.NetworkSettings.Networks {
			if n != nil && n.IPAddress != "" {
				e.IP = n.IPAddress
				break
			}
		}
	}
	return e, nil
}

// GarantirRede cria a rede bridge do painel se ela não existir.
func (c *Cliente) GarantirRede(ctx context.Context, nome string) error {
	if _, err := c.cli.NetworkInspect(ctx, nome, network.InspectOptions{}); err == nil {
		return nil
	} else if !client.IsErrNotFound(err) {
		return err
	}
	_, err := c.cli.NetworkCreate(ctx, nome, network.CreateOptions{Driver: "bridge"})
	// Corrida com outro processo criando a mesma rede não é erro.
	if err != nil && strings.Contains(err.Error(), "already exists") {
		return nil
	}
	return err
}

// Garantir cria o container se ele ainda não existir. Devolve true se criou.
func (c *Cliente) Garantir(ctx context.Context, s Spec) (bool, error) {
	est, err := c.Inspecionar(ctx, s.Nome)
	if err != nil {
		return false, err
	}
	if est.Existe {
		return false, nil
	}
	if s.Rede != "" {
		if err := c.GarantirRede(ctx, s.Rede); err != nil {
			return false, fmt.Errorf("garantir rede %s: %w", s.Rede, err)
		}
	}

	var env []string
	for k, v := range s.Env {
		env = append(env, k+"="+v)
	}
	cfg := &container.Config{
		Image:     s.Imagem,
		Env:       env,
		Cmd:       s.Comando,
		Labels:    s.Rotulos,
		Tty:       s.TTY,
		OpenStdin: s.TTY,
	}
	host := &container.HostConfig{
		Binds: s.Binds,
		// O painel é o dono do ciclo de vida: o docker não deve ressuscitar
		// nada por conta própria, senão o auto-desligar briga com ele.
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyDisabled},
	}
	var redes *network.NetworkingConfig
	if s.Rede != "" {
		redes = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{s.Rede: {}},
		}
	}

	_, err = c.cli.ContainerCreate(ctx, cfg, host, redes, nil, s.Nome)
	if err != nil && (client.IsErrNotFound(err) || strings.Contains(err.Error(), "No such image")) {
		// Primeira vez: baixa a imagem e tenta de novo.
		if perr := c.BaixarImagem(ctx, s.Imagem); perr != nil {
			return false, fmt.Errorf("baixar imagem %s: %w", s.Imagem, perr)
		}
		_, err = c.cli.ContainerCreate(ctx, cfg, host, redes, nil, s.Nome)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// BaixarImagem faz o docker pull e espera terminar.
func (c *Cliente) BaixarImagem(ctx context.Context, ref string) error {
	r, err := c.cli.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(io.Discard, r) // o pull só termina quando o stream acaba
	return err
}

// Ligar inicia o container.
func (c *Cliente) Ligar(ctx context.Context, nome string) error {
	return c.cli.ContainerStart(ctx, nome, container.StartOptions{})
}

// Parar para o container, dando `graca` segundos para ele salvar antes do
// SIGKILL. Minecraft precisa desse tempo para gravar o mundo.
func (c *Cliente) Parar(ctx context.Context, nome string, graca int) error {
	return c.cli.ContainerStop(ctx, nome, container.StopOptions{Timeout: &graca})
}

// Reiniciar reinicia o container.
func (c *Cliente) Reiniciar(ctx context.Context, nome string, graca int) error {
	return c.cli.ContainerRestart(ctx, nome, container.StopOptions{Timeout: &graca})
}

// Remover apaga o container (não apaga o volume de dados).
func (c *Cliente) Remover(ctx context.Context, nome string) error {
	err := c.cli.ContainerRemove(ctx, nome, container.RemoveOptions{Force: true})
	if err != nil && client.IsErrNotFound(err) {
		return nil
	}
	return err
}

// temTTY diz se o container foi criado em modo TTY. Importa porque o stream
// de log do Docker vem multiplexado (com um cabeçalho binário por pedaço)
// quando NÃO é TTY — e sem desmultiplexar isso aparece como lixo na tela.
func (c *Cliente) temTTY(ctx context.Context, nome string) bool {
	j, err := c.cli.ContainerInspect(ctx, nome)
	if err != nil || j.Config == nil {
		return false
	}
	return j.Config.Tty
}

// Logs devolve as últimas `linhas` linhas do container.
func (c *Cliente) Logs(ctx context.Context, nome string, linhas int) ([]string, error) {
	tty := c.temTTY(ctx, nome)
	r, err := c.cli.ContainerLogs(ctx, nome, container.LogsOptions{
		ShowStdout: true, ShowStderr: true, Tail: fmt.Sprint(linhas),
	})
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var bruto io.Reader = r
	if !tty {
		var saida, erros bytes.Buffer
		if _, err := stdcopy.StdCopy(&saida, &erros, r); err != nil && err != io.EOF {
			return nil, err
		}
		saida.Write(erros.Bytes())
		bruto = &saida
	}

	sc := bufio.NewScanner(bruto)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var out []string
	for sc.Scan() {
		out = append(out, limpar(sc.Text()))
	}
	return out, sc.Err()
}

// SeguirLogs abre um stream de log ao vivo a partir de agora, já
// desmultiplexado quando o container não é TTY.
func (c *Cliente) SeguirLogs(ctx context.Context, nome string, desde time.Time) (io.ReadCloser, error) {
	tty := c.temTTY(ctx, nome)
	r, err := c.cli.ContainerLogs(ctx, nome, container.LogsOptions{
		ShowStdout: true, ShowStderr: true, Follow: true, Tail: "0",
		Since: desde.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil, err
	}
	if tty {
		return r, nil
	}
	// Desmultiplexa num pipe, para quem chama continuar lendo linhas.
	pr, pw := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(pw, pw, r)
		_ = r.Close()
		_ = pw.CloseWithError(err)
	}()
	return leitorComFecho{Reader: pr, fechar: func() error {
		_ = pr.Close()
		return r.Close()
	}}, nil
}

// leitorComFecho junta um leitor com a função de fechar o que está atrás.
type leitorComFecho struct {
	io.Reader
	fechar func() error
}

func (l leitorComFecho) Close() error { return l.fechar() }

type statsBruto struct {
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

// MemoriaMB devolve a RAM em uso pelo container, em MiB. Desconta o cache de
// arquivos (inactive_file), senão o número vira "tudo que já foi lido do disco".
func (c *Cliente) MemoriaMB(ctx context.Context, nome string) (float64, error) {
	resp, err := c.cli.ContainerStatsOneShot(ctx, nome)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var s statsBruto
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return 0, err
	}
	uso := s.MemoryStats.Usage
	for _, k := range []string{"inactive_file", "total_inactive_file", "cache"} {
		if v, ok := s.MemoryStats.Stats[k]; ok {
			if v <= uso {
				uso -= v
			}
			break
		}
	}
	return float64(uso) / (1024 * 1024), nil
}

// limpar tira o \r que o modo TTY deixa no fim das linhas e caracteres de
// controle de cor que sujam o HTML.
func limpar(s string) string {
	s = strings.TrimRight(s, "\r\n")
	return s
}

// Recriar destrói e recria o container a partir da spec, mantendo os binds —
// e portanto o mundo do jogo. É a operação que troca mod, loader ou versão
// do jogo sem perder nada.
//
// Operação de primeira classe de propósito: trocar mod é mudar variável de
// ambiente, e variável de ambiente só muda na criação do container.
func (c *Cliente) Recriar(ctx context.Context, s Spec, graca int) error {
	est, err := c.Inspecionar(ctx, s.Nome)
	if err != nil {
		return err
	}
	if est.Existe {
		if est.Rodando {
			if err := c.Parar(ctx, s.Nome, graca); err != nil {
				return fmt.Errorf("parar antes de recriar: %w", err)
			}
		}
		if err := c.Remover(ctx, s.Nome); err != nil {
			return fmt.Errorf("remover container antigo: %w", err)
		}
	}
	if _, err := c.Garantir(ctx, s); err != nil {
		return fmt.Errorf("criar container novo: %w", err)
	}
	return nil
}
