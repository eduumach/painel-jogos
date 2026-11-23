package dockersvc

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRecriarPreservaDados prova o que a tela promete: recriar o container
// (que é como se troca mod, loader ou versão do jogo) destrói e refaz o
// container mas NÃO perde o que está na pasta de dados.
//
// Todo o acesso ao arquivo é feito POR DENTRO de containers, de propósito:
// assim o teste prova que o bind sobrevive, e não só que um arquivo local
// continuou existindo.
//
// Usa alpine em vez de Minecraft porque o que se testa aqui é a semântica do
// bind, não o jogo — e assim roda em segundos.
//
// Precisa de PAINEL_TESTE_PASTA com um caminho que o daemon do Docker
// consegue resolver (ver o alvo `teste` do Makefile). Sem isso, pula.
func TestRecriarPreservaDados(t *testing.T) {
	pasta := os.Getenv("PAINEL_TESTE_PASTA")
	if pasta == "" {
		t.Skip("defina PAINEL_TESTE_PASTA com um caminho visível pelo daemon do Docker (use `make teste`)")
	}

	c, err := Novo()
	if err != nil {
		t.Skip("sem cliente docker:", err)
	}
	defer c.Fechar()

	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelar()
	if _, err := c.Versao(ctx); err != nil {
		t.Skip("docker não respondeu:", err)
	}

	const (
		nome     = "painel-teste-recriar"
		conteudo = "este mundo precisa sobreviver a uma troca de mods"
	)

	// spec muda a variável de ambiente entre as duas versões: é exatamente
	// isso que obriga a recriar o container em vez de só reiniciar.
	spec := func(marca string, cmd []string) Spec {
		return Spec{
			Nome:    nome,
			Imagem:  "alpine:3.21",
			Env:     map[string]string{"MARCA": marca},
			Binds:   []string{pasta + ":/data"},
			Comando: cmd,
			Rotulos: map[string]string{"painel-jogos.teste": "recriar"},
		}
	}

	limpar := func() {
		ctx, cancelar := context.WithTimeout(context.Background(), time.Minute)
		defer cancelar()
		_ = c.Remover(ctx, nome)
	}
	t.Cleanup(limpar)
	limpar()

	// 1. Container "antes" escreve o mundo dentro do bind.
	if _, err := c.Garantir(ctx, spec("antes",
		[]string{"sh", "-c", "echo \"$MARCA:" + conteudo + "\" > /data/mundo.txt"})); err != nil {
		t.Fatal("criar container:", err)
	}
	if err := c.Ligar(ctx, nome); err != nil {
		t.Fatal("ligar container:", err)
	}
	if err := esperarSair(ctx, c, nome); err != nil {
		t.Fatal("esperar o container escrever:", err)
	}
	antes, err := c.Inspecionar(ctx, nome)
	if err != nil || !antes.Existe {
		t.Fatalf("container não existe depois de criar: %v", err)
	}

	// 2. Recria com variável de ambiente diferente — a troca de "mods".
	if err := c.Recriar(ctx, spec("depois", []string{"cat", "/data/mundo.txt"}), 10); err != nil {
		t.Fatal("recriar:", err)
	}

	depois, err := c.Inspecionar(ctx, nome)
	if err != nil {
		t.Fatal("inspecionar depois:", err)
	}
	if !depois.Existe {
		t.Fatal("container sumiu depois de recriar")
	}
	if depois.ID == antes.ID {
		t.Fatal("o container não foi recriado de verdade: mesmo ID")
	}

	// 3. O container novo lê o mundo de volta. Se o bind tivesse sido
	//    perdido, o cat falharia e o log viria vazio.
	if err := c.Ligar(ctx, nome); err != nil {
		t.Fatal("ligar container novo:", err)
	}
	if err := esperarSair(ctx, c, nome); err != nil {
		t.Fatal("esperar o container ler:", err)
	}
	linhas, err := c.Logs(ctx, nome, 20)
	if err != nil {
		t.Fatal("ler logs do container novo:", err)
	}
	lido := strings.Join(linhas, "\n")
	if !strings.Contains(lido, conteudo) {
		t.Fatalf("o container novo não enxergou o mundo gravado antes.\nlogs: %q", lido)
	}
	// Quem escreveu foi o container "antes": o conteúdo tem que ter a marca
	// antiga, provando que é o mesmo arquivo e não um recriado agora.
	if !strings.Contains(lido, "antes:") {
		t.Fatalf("o arquivo não é o original (marca errada).\nlogs: %q", lido)
	}
	t.Logf("mundo preservado através do recriar: %q", strings.TrimSpace(lido))
	t.Logf("container antigo %s → novo %s", antes.ID[:12], depois.ID[:12])
}

// esperarSair espera o container terminar de rodar.
func esperarSair(ctx context.Context, c *Cliente, nome string) error {
	prazo := time.Now().Add(60 * time.Second)
	for {
		e, err := c.Inspecionar(ctx, nome)
		if err != nil {
			return err
		}
		if e.Existe && !e.Rodando && e.Status == "exited" {
			return nil
		}
		if time.Now().After(prazo) {
			return context.DeadlineExceeded
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
