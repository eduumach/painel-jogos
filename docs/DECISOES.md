# Decisões de desenho

Onde mora a explicação longa de *por que* o painel é do jeito que é. No código
só ficam os comentários curtos de porquê — os que cabem em uma ou duas linhas
e que o código sozinho não consegue dizer. Qualquer coisa maior que isso vem
parar aqui.

Cada decisão tem o contexto, o que foi escolhido, o que isso custa e onde o
código correspondente está.

---

## 1. Wake-on-connect feito no próprio controlador, não com lazymc

**Onde no código:** `internal/games/minecraft_wake.go`

### O problema

O jogador precisa ver o servidor na lista do Minecraft mesmo com ele
desligado, e o servidor precisa ligar quando alguém tenta entrar. Existem duas
ferramentas prontas para isso, e as duas estão vivas (novembro de 2026):

| | situação |
|---|---|
| [`timvisee/lazymc`](https://github.com/timvisee/lazymc) | ativo, ~887 ★, último push jul/2026 |
| [`joesturge/lazymc-docker-proxy`](https://github.com/joesturge/lazymc-docker-proxy) | ativo, ~93 ★, último push nov/2026 |

### A decisão

Implementar no controlador, em cerca de 200 linhas (`internal/mcproto` mais o
tratador em `minecraft_wake.go`).

Os motivos, em ordem de peso:

1. **Conflito de dono do ciclo de vida.** A documentação do
   `lazymc-docker-proxy` diz que o container do jogo deve usar `restart: no` e
   ser *"managed solely by the lazymc container"*. Só que aqui o dono do ciclo
   de vida é o painel: ele tem os botões, o cronômetro de inatividade, a
   carência, o "sempre ligado" e o histórico. Dois processos decidindo quando
   ligar e desligar o mesmo container brigam, e o cronômetro de inatividade
   vira ficção.
2. **Duas fontes de verdade.** A configuração do lazymc vive em *labels* de
   container; a nossa vive no banco e se edita pela tela. Manter as duas em
   sincronia é trabalho recorrente sem retorno.
3. **Custo zero contra um container a mais.** O gateway é uma goroutine com um
   `net.Listener`. O lazymc seria um container por grupo de servidores, com
   RAM e ciclo de vida próprios.
4. **Precisamos do nome do jogador no momento do login.** O pacote de login
   traz o nick, e é com ele que se decide se vale acordar (ver decisão 2). Com
   o lazymc na frente, essa decisão — e o registro de quem tentou — ficaria
   fora do nosso alcance.
5. **A superfície de protocolo é pequena e estável.** Handshake, Server List
   Ping, ping/pong e o Disconnect do login não mudam desde a 1.7.

### O que custa

- O gateway é o único caminho de entrada: com o painel fora do ar, conexão
  nova não entra. Quem já está jogando continua, porque o container do jogo
  não cai junto.
- O servidor de Minecraft vê o IP do painel, não o do jogador. É o mesmo
  efeito colateral que o lazymc tem sem *proxy protocol*.

---

## 2. Só o login de quem está na whitelist pode acordar o servidor

**Onde no código:** `internal/games/minecraft_wake.go` (quem fala o protocolo)
e `internal/manager/view.go`, em `MayWake` (quem autoriza).

### O problema

A porta 25565 fica aberta para a internet, então ela leva varredura de bot o
dia inteiro. Se qualquer pacote acordasse o servidor, a conta de inatividade
viraria piada e a máquina ficaria ligada à toa.

### A decisão

- **Server List Ping nunca liga nada.** É o que todo bot faz; ele recebe só o
  MOTD de "dormindo".
- **Só o pacote de login pode acordar**, e só se o nick estiver na whitelist.
  Quem não está recebe uma recusa educada e nada sobe.
- **Whitelist vazia significa ninguém** — de propósito. Por isso ela é
  obrigatória na criação do servidor.
- **Carência entre acordadas** (2 minutos), para quem insistir não conseguir
  ligar e desligar a máquina em laço.
- **Toda tentativa recusada vai para o histórico** com nick, IP e motivo.

### O limite conhecido

No estágio de login o nome ainda **não foi verificado com a Mojang** — a
autenticação acontece depois. Então alguém que saiba um nick da whitelist
consegue *acordar* o servidor, mas **não consegue entrar**: o servidor roda
com `online-mode=true` e `enforce-whitelist=true`.

O estrago possível é o servidor subir sem ninguém usar, e aí o auto-desligar o
derruba em poucos minutos. Fechar isso de vez só tirando a porta da internet e
deixando o acesso pelo Tailscale.

---

## Decisões curtas, registradas no próprio código

Estas cabem em uma ou duas linhas e ficam ao lado do código que elas explicam,
que é onde são úteis. A lista existe para saber que elas estão lá:

| assunto | onde |
|---|---|
| `STOP_DURATION` do itzg vs. a carência do `docker stop` — matar a JVM no meio do save corrompe o mundo | `internal/templates/data/minecraft.toml`, `internal/manager/manager.go` |
| a escuta da porta de jogo não pode herdar o contexto da requisição HTTP | `internal/manager/manager.go`, em `openPort` |
| o ambiente fixo do template não é copiado para o banco | `internal/templates/templates.go`, em `Apply` |
| a pasta de dados precisa estar no mesmo caminho dentro e fora do container | `internal/options/options.go` |
| o painel nunca apaga pasta de dados | `internal/manager/actions.go`, `internal/store/servers.go` |
| o log do Docker vem multiplexado quando o container não é TTY | `internal/dockersvc/dockersvc.go` |
| devolver ao cliente o mesmo número de protocolo evita o "versão incompatível" vermelho | `internal/mcproto/mcproto.go` |
| o `]: ` no parse de log evita confundir chat com entrada de jogador | `internal/games/minecraft.go` |
| sem `WriteTimeout` no servidor HTTP, porque o SSE é uma resposta que não acaba | `cmd/panel/main.go` |
| uma conexão só no SQLite (modernc não gosta de escrita concorrente) | `internal/store/store.go` |

Para o que é operação — como subir, como atualizar, onde fica cada coisa — o
lugar é o [README](../README.md).
