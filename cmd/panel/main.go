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
	"painel-jogos/internal/manager"
	"painel-jogos/internal/options"
	"painel-jogos/internal/store"
	"painel-jogos/internal/web"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	web.Version = version
	cmd := "serve"
	if len(args) > 0 && !isFlag(args[0]) {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		return serve(args)
	case "seed":
		return seed(args)
	case "version":
		fmt.Printf("painel-jogos %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return nil
	case "ajuda", "help", "-h", "--help":
		fmt.Print(helpText)
		return nil
	default:
		return fmt.Errorf("comando desconhecido %q — use servir, semear ou versao", cmd)
	}
}

const helpText = `painel-jogos — servidores de jogo sob demanda

  painel                     sobe o painel (padrão: porta 8099)
  painel --porta 9000        escolhe a porta
  painel --dados CAMINHO     escolhe a pasta de dados
  painel semear --demo       enche o banco com dados de demonstração
  painel semear --limpar     apaga só os dados de demonstração
  painel versao              mostra a versão

Na primeira execução o painel cria tudo sozinho e pede a senha na tela.
`

func isFlag(s string) bool { return len(s) > 0 && s[0] == '-' }

func openStore(opts options.Options, needDocker bool) (*store.Store, *dockersvc.Client, error) {
	if err := opts.Prepare(); err != nil {
		return nil, nil, err
	}
	st, err := store.Open(opts.DBPath())
	if err != nil {
		return nil, nil, fmt.Errorf("banco %s: %w", opts.DBPath(), err)
	}
	if !needDocker {
		return st, nil, nil
	}
	dk, err := dockersvc.New()
	if err != nil {
		st.Close()
		return nil, nil, fmt.Errorf("cliente docker: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	v, err := dk.Version(ctx)
	if err != nil {
		st.Close()
		dk.Close()
		return nil, nil, dockerError(err)
	}
	slog.Info("docker ok", "version", v)
	return st, dk, nil
}

func dockerError(err error) error {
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

func serve(args []string) error {
	opts := options.Defaults()
	fs := flag.NewFlagSet("painel", flag.ContinueOnError)
	opts.Register(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	setupLogging(opts.Log)

	slog.Info("painel-jogos iniciando", "version", version,
		"system", runtime.GOOS+"/"+runtime.GOARCH, "port", opts.Port, "data", opts.Data)

	st, dk, err := openStore(opts, true)
	if err != nil {
		return err
	}
	defer st.Close()
	defer dk.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	g, err := manager.New(opts, st, dk)
	if err != nil {
		return err
	}
	gw := gateway.New(g)
	defer gw.CloseAll()
	g.Start(ctx, gw)

	srvWeb, err := web.New(g)
	if err != nil {
		return err
	}
	srvHTTP := &http.Server{
		Addr:              ":" + strconv.Itoa(opts.Port),
		Handler:           srvWeb.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: the SSE stream is a response that never ends.
	}

	if hash, ok, _ := st.Setting(store.KeyPasswordHash); !ok || hash == "" {
		slog.Info("primeira execução: abra o painel no navegador para definir a senha",
			"address", fmt.Sprintf("http://localhost:%d", opts.Port))
	}

	errs := make(chan error, 1)
	go func() {
		slog.Info("painel no ar", "address", fmt.Sprintf("http://0.0.0.0:%d", opts.Port))
		if err := srvHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		slog.Info("encerrando (sinal recebido)")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srvHTTP.Shutdown(shutdownCtx)
}

func setupLogging(level string) {
	var n slog.Level
	switch level {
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
