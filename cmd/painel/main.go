// Comando painel: controlador dos servidores de jogo do dragon.
//
// Uso:
//
//	painel servir [-config config.toml]   sobe o painel (padrão)
//	painel hash <senha>                   gera o hash para painel.senha_hash
//	painel versao                         mostra a versão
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
	"strconv"
	"syscall"
	"time"

	"painel-jogos/internal/config"
	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/gateway"
	"painel-jogos/internal/gerente"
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
	cmd := "servir"
	if len(args) > 0 && !isFlag(args[0]) {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "servir":
		return servir(args)
	case "hash":
		return gerarHash(args)
	case "versao", "version":
		fmt.Println("painel-jogos", versao)
		return nil
	default:
		return fmt.Errorf("comando desconhecido %q (use servir, hash ou versao)", cmd)
	}
}

func isFlag(s string) bool { return len(s) > 0 && s[0] == '-' }

func gerarHash(args []string) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("uso: painel hash <senha>")
	}
	h, err := web.GerarHash(args[0])
	if err != nil {
		return err
	}
	fmt.Println(h)
	return nil
}

func servir(args []string) error {
	fs := flag.NewFlagSet("servir", flag.ContinueOnError)
	caminho := fs.String("config", valorEnv("PAINEL_CONFIG", "config.toml"), "caminho do config.toml")
	nivel := fs.String("log", valorEnv("PAINEL_LOG", "info"), "nível de log: debug, info, warn, error")
	if err := fs.Parse(args); err != nil {
		return err
	}
	configurarLog(*nivel)

	cfg, err := config.Carregar(*caminho)
	if err != nil {
		return fmt.Errorf("config %s: %w", *caminho, err)
	}
	slog.Info("painel-jogos iniciando", "versao", versao, "config", *caminho,
		"porta", cfg.Painel.Porta, "servidores", len(cfg.Servidores))

	st, err := store.Abrir(cfg.Painel.Banco)
	if err != nil {
		return fmt.Errorf("banco %s: %w", cfg.Painel.Banco, err)
	}
	defer st.Fechar()
	slog.Info("banco aberto", "caminho", cfg.Painel.Banco)

	dk, err := dockersvc.Novo()
	if err != nil {
		return fmt.Errorf("cliente docker: %w", err)
	}
	defer dk.Fechar()

	ctxVersao, cancelaVersao := context.WithTimeout(context.Background(), 10*time.Second)
	v, err := dk.Versao(ctxVersao)
	cancelaVersao()
	if err != nil {
		return fmt.Errorf("falando com o docker (o socket está montado?): %w", err)
	}
	slog.Info("docker ok", "versao", v)

	ctx, cancelar := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancelar()

	g, err := gerente.Novo(cfg, st, dk)
	if err != nil {
		return err
	}
	g.Iniciar(ctx)

	gw := gateway.Novo(g)
	if err := gw.Iniciar(ctx); err != nil {
		return fmt.Errorf("gateway: %w", err)
	}
	defer gw.Fechar()

	srvWeb, err := web.Novo(cfg, g)
	if err != nil {
		return err
	}
	srvHTTP := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Painel.Porta),
		Handler:           srvWeb.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Sem WriteTimeout: o SSE é uma resposta que nunca termina.
	}

	erros := make(chan error, 1)
	go func() {
		slog.Info("painel no ar", "endereco", "http://0.0.0.0:"+strconv.Itoa(cfg.Painel.Porta))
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

func valorEnv(k, padrao string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return padrao
}
