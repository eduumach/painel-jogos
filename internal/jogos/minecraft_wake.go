package jogos

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"painel-jogos/internal/mcproto"
	"painel-jogos/internal/modelo"
)

// protoMinecraft é o wake-on-connect do Minecraft.
//
// Por que implementar aqui em vez de usar lazymc / lazymc-docker-proxy: ver a
// seção "wake-on-connect" do README. Resumo: aquelas ferramentas querem ser
// as donas do ciclo de vida do container ("managed solely by the lazymc
// container"), e aqui o dono é o painel — ele tem os botões, o cronômetro de
// inatividade, a whitelist e o histórico de sessões.
//
// A porta do jogo fica aberta para a internet, então a regra é:
//
//   - Server List Ping NUNCA liga nada. Qualquer bot faz esse ping; ele só
//     recebe o MOTD de "dormindo".
//   - Só o pacote de login pode acordar, e só se o nome vier na whitelist.
//     Quem não está na lista recebe uma recusa educada, e a tentativa vai
//     para o histórico.
//
// Limite conhecido e documentado: no estágio de login o nome ainda não foi
// verificado com a Mojang (a autenticação vem depois), então alguém que saiba
// um nick da whitelist consegue acordar o servidor — mas não consegue entrar,
// porque o servidor roda com online-mode=true e whitelist. Contra isso há a
// carência entre acordadas (espera_entre_wakes_seg) e o próprio
// auto-desligar.
type protoMinecraft struct{}

// Atender trata uma conexão de cliente do Minecraft.
func (protoMinecraft) Atender(ctx context.Context, c net.Conn, s modelo.Servidor, a Alvo) error {
	// Caminho normal: servidor no ar, o gateway só costura os dois lados e
	// sai da frente. Nada de parsing, nada de overhead por pacote.
	if a.Pronto() {
		return costurar(ctx, c, a.Backend(), nil)
	}

	// Servidor dormindo (ou subindo): precisamos falar o protocolo.
	grav := &gravador{r: c}
	br := bufio.NewReader(grav)

	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	h, err := mcproto.LerHandshake(br)
	if err != nil {
		if errors.Is(err, mcproto.ErrLegado) {
			return nil // ping pré-1.7: ignoramos
		}
		return err
	}

	switch h.ProximoEst {
	case mcproto.EstadoStatus:
		return responderDormindo(c, br, h, s, a)
	case mcproto.EstadoLogin:
		return tratarLogin(ctx, c, br, grav, s, a)
	default:
		return nil
	}
}

// responderDormindo atende a lista de servidores do jogo. Não liga nada.
func responderDormindo(c net.Conn, br *bufio.Reader, h *mcproto.Handshake, s modelo.Servidor, a Alvo) error {
	motd, versao := s.MotdDormindo, "dormindo"
	if a.Estado() == "subindo" {
		motd = "§e§lLigando…§r §7espere alguns segundos e entre"
		versao = "ligando"
	}
	// Depois do handshake o cliente manda o Status Request (0x00) e só então
	// espera a resposta. Leitura best-effort: se ele não mandar, respondemos
	// de todo jeito.
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, _ = mcproto.LerPacote(br)

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := mcproto.ResponderStatus(c, h.Protocolo, versao, motd); err != nil {
		return err
	}
	// O cliente manda um Ping Request em seguida para medir latência. Se não
	// mandar, não é erro.
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = mcproto.ResponderPing(br, c)
	return nil
}

// tratarLogin é o único caminho que pode acordar o servidor.
func tratarLogin(ctx context.Context, c net.Conn, br *bufio.Reader, grav *gravador, s modelo.Servidor, a Alvo) error {
	nome, err := mcproto.LerNomeLogin(br)
	if err != nil || nome == "" {
		// Sem nome não há como conferir a whitelist: não liga nada.
		a.Recusado("?", remoto(c), "pacote de login ilegível")
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return mcproto.RecusarLogin(c, "Não entendi seu pedido de entrada.")
	}

	if ok, porque := a.PodeAcordar(nome); !ok {
		a.Recusado(nome, remoto(c), porque)
		slog.Warn("gateway: login recusado", "servidor", s.ID, "jogador", nome,
			"remoto", remoto(c), "motivo", porque)
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return mcproto.RecusarLogin(c, mensagemRecusa(porque))
	}

	slog.Info("gateway: acordando servidor", "servidor", s.ID, "jogador", nome, "remoto", remoto(c))
	a.Acordar(nome, "login de "+nome+" ("+remoto(c)+")")

	// Seguramos a conexão esperando o servidor ficar pronto. Acima de ~30s o
	// cliente do Minecraft desiste sozinho, por isso o limite.
	if esperarPronto(ctx, a, time.Duration(s.EsperaLoginSeg)*time.Second) {
		_ = c.SetReadDeadline(time.Time{})
		_ = c.SetWriteDeadline(time.Time{})
		// Repassa tudo que já tiramos do socket e segue costurando.
		return costurar(ctx, c, a.Backend(), grav.Bytes())
	}

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return mcproto.RecusarLogin(c,
		"O servidor está ligando — isso leva cerca de um minuto.\n\nEntre de novo em alguns segundos.")
}

func mensagemRecusa(motivo string) string {
	switch motivo {
	case motivoForaDaWhitelist:
		return "Você não está na lista de quem pode jogar neste servidor.\n\nPeça para o dono te adicionar."
	case motivoWhitelistVazia:
		return "Este servidor ainda não tem ninguém na lista de jogadores.\n\nO dono precisa configurar isso no painel."
	case motivoCarencia:
		return "Alguém acabou de pedir para ligar o servidor.\n\nEspere um pouco e entre de novo."
	default:
		return "Não foi possível ligar o servidor agora."
	}
}

// Motivos de recusa, compartilhados com o painel.
const (
	motivoForaDaWhitelist = "fora da whitelist"
	motivoWhitelistVazia  = "whitelist vazia"
	motivoCarencia        = "carência entre acordadas"
)

// MotivoForaDaWhitelist e companhia, para o pacote gerente usar os mesmos
// textos sem duplicar literal.
const (
	MotivoForaDaWhitelist = motivoForaDaWhitelist
	MotivoWhitelistVazia  = motivoWhitelistVazia
	MotivoCarencia        = motivoCarencia
)

func remoto(c net.Conn) string {
	if c.RemoteAddr() == nil {
		return "?"
	}
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return c.RemoteAddr().String()
	}
	return host
}

// esperarPronto espera o servidor ficar pronto, até o limite.
func esperarPronto(ctx context.Context, a Alvo, limite time.Duration) bool {
	fim := time.Now().Add(limite)
	tic := time.NewTicker(time.Second)
	defer tic.Stop()
	for {
		if a.Pronto() {
			return true
		}
		if time.Now().After(fim) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-tic.C:
		}
	}
}

// costurar liga o cliente ao servidor de jogo. `prefixo` são os bytes que já
// lemos do cliente e que o servidor ainda precisa receber.
func costurar(ctx context.Context, cliente net.Conn, backend string, prefixo []byte) error {
	if backend == "" {
		return errors.New("gateway: servidor sem endereço")
	}
	var d net.Dialer
	alvo, err := d.DialContext(ctx, "tcp", backend)
	if err != nil {
		return err
	}
	defer alvo.Close()

	if len(prefixo) > 0 {
		if _, err := alvo.Write(prefixo); err != nil {
			return err
		}
	}

	fim := make(chan error, 2)
	go func() {
		_, err := io.Copy(alvo, cliente)
		meioFechar(alvo)
		fim <- err
	}()
	go func() {
		_, err := io.Copy(cliente, alvo)
		meioFechar(cliente)
		fim <- err
	}()
	// Basta um lado terminar; o defer fecha o resto.
	<-fim
	return nil
}

func meioFechar(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.CloseWrite()
	}
}

// gravador é um io.Reader que guarda tudo que leu, para podermos repassar ao
// servidor real os bytes que o bufio já consumiu do socket.
type gravador struct {
	r   io.Reader
	buf bytes.Buffer
}

func (g *gravador) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if n > 0 {
		g.buf.Write(p[:n])
	}
	return n, err
}

func (g *gravador) Bytes() []byte { return g.buf.Bytes() }
