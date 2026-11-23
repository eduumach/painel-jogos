// Comando painel: controlador dos servidores de jogo.
//
// Não existe arquivo de configuração: na primeira execução o painel cria o
// banco, sobe e pede a senha na própria tela.
//
//	painel                    sobe o painel na 8099
//	painel --porta 9000       outra porta
//	painel --dados CAMINHO    outra pasta de dados
//	painel semear --demo      enche o banco com dados de demonstração
//	painel semear --limpar    apaga só os dados de demonstração
//	painel versao
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/gateway"
	"painel-jogos/internal/gerente"
	"painel-jogos/internal/opcoes"
	"painel-jogos/internal/store"
	"painel-jogos/internal/web"
)

// versao é preenchida no build com -ldflags.
var versao = "dev"

func main() {
	if err := rodar(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func rodar(args []string) error {
	web.Versao = versao
	cmd := "servir"
	if len(args) > 0 && !eFlag(args[0]) {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "servir":
		return servir(args)
	case "semear":
		return semear(args)
	case "versao", "version":
		fmt.Printf("painel-jogos %s (%s/%s)\n", versao, runtime.GOOS, runtime.GOARCH)
		return nil
	case "ajuda", "help", "-h", "--help":
		fmt.Print(ajuda)
		return nil
	default:
		return fmt.Errorf("comando desconhecido %q — use servir, semear ou versao", cmd)
	}
}

const ajuda = `painel-jogos — servidores de jogo sob demanda

  painel                     sobe o painel (padrão: porta 8099)
  painel --porta 9000        escolhe a porta
  painel --dados CAMINHO     escolhe a pasta de dados
  painel semear --demo       enche o banco com dados de demonstração
  painel semear --limpar     apaga só os dados de demonstração
  painel versao              mostra a versão

Na primeira execução o painel cria tudo sozinho e pede a senha na tela.
`

func eFlag(s string) bool { return len(s) > 0 && s[0] == '-' }

// abrir prepara pasta de dados, banco e cliente docker — o que todos os
// comandos precisam.
func abrir(op opcoes.Opcoes, precisaDocker bool) (*store.Store, *dockersvc.Cliente, error) {
	if err := op.Preparar(); err != nil {
		return nil, nil, err
	}
	st, err := store.Abrir(op.Banco())
	if err != nil {
		return nil, nil, fmt.Errorf("banco %s: %w", op.Banco(), err)
	}
	if !precisaDocker {
		return st, nil, nil
	}
	dk, err := dockersvc.Novo()
	if err != nil {
		st.Fechar()
		return nil, nil, fmt.Errorf("cliente docker: %w", err)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	v, err := dk.Versao(ctx)
	if err != nil {
		st.Fechar()
		dk.Fechar()
		return nil, nil, erroDocker(err)
	}
	slog.Info("docker ok", "versao", v)
	return st, dk, nil
}

// erroDocker transforma o erro cru numa mensagem que diz o que fazer, em vez
// de despejar um stack trace em cima de quem só queria jogar.
func erroDocker(err error) error {
	switch runtime.GOOS {
	case "windows":
		return fmt.Errorf(`não consegui falar com o Docker.

Instale o Docker Desktop (com WSL2) e deixe ele rodando antes de abrir o painel.
Se o Docker está em outro endereço, aponte a variável DOCKER_HOST para ele.

detalhe técnico: %w`, err)
	default:
		return fmt.Errorf(`não consegui falar com o Docker.

Confira se o serviço está no ar (systemctl status docker) e se o seu usuário
está no grupo docker (id | grep docker). Rodando em container, o socket
/var/run/docker.sock precisa estar montado.

detalhe técnico: %w`, err)
	}
}

func servir(args []string) error {
	op := opcoes.Padrao()
	fs := flag.NewFlagSet("painel", flag.ContinueOnError)
	op.Registrar(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	configurarLog(op.Log)

	slog.Info("painel-jogos iniciando", "versao", versao,
		"sistema", runtime.GOOS+"/"+runtime.GOARCH, "porta", op.Porta, "dados", op.Dados)

	st, dk, err := abrir(op, true)
	if err != nil {
		return err
	}
	defer st.Fechar()
	defer dk.Fechar()

	ctx, cancelar := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancelar()

	g, err := gerente.Novo(op, st, dk)
	if err != nil {
		return err
	}
	gw := gateway.Novo(g)
	defer gw.FecharTudo()
	g.Iniciar(ctx, gw)

	srvWeb, err := web.Novo(g)
	if err != nil {
		return err
	}
	srvHTTP := &http.Server{
		Addr:              ":" + strconv.Itoa(op.Porta),
		Handler:           srvWeb.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Sem WriteTimeout: o SSE é uma resposta que nunca termina.
	}

	if hash, ok, _ := st.Ajuste(store.ChaveSenhaHash); !ok || hash == "" {
		slog.Info("primeira execução: abra o painel no navegador para definir a senha",
			"endereco", fmt.Sprintf("http://localhost:%d", op.Porta))
	}

	erros := make(chan error, 1)
	go func() {
		slog.Info("painel no ar", "endereco", fmt.Sprintf("http://0.0.0.0:%d", op.Porta))
		if err := srvHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erros <- err
		}
	}()

	select {
	case err := <-erros:
		return err
	case <-ctx.Done():
		slog.Info("encerrando (sinal recebido)")
	}

	// Os servidores de jogo continuam no ar: o painel caindo não derruba a
	// brincadeira de ninguém. As sessões abertas são reconciliadas pelo RCON
	// na próxima subida.
	desl, cancelaDesl := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelaDesl()
	return srvHTTP.Shutdown(desl)
}

func configurarLog(nivel string) {
	var n slog.Level
	switch nivel {
	case "debug":
		n = slog.LevelDebug
	case "warn":
		n = slog.LevelWarn
	case "error":
		n = slog.LevelError
	default:
		n = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: n})))
}
