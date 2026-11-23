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

## 3. Mods: lista no banco, aplicação só ao recriar o container

**Onde no código:** `internal/manager/mods.go`, `internal/store/mods.go`

Juntar ou tirar um mod mexe só no banco. A lista vira as variáveis
`MODRINTH_PROJECTS` e `CURSEFORGE_FILES` do container, e **variável de
ambiente só muda quando o container é criado** — por isso "aplicar" é uma
recriação, e não um restart. O volume de dados é o mesmo, então o mundo e o
histórico atravessam a troca.

Guardar a lista no banco, e não só na variável, é o que permite saber de cada
mod o título, o resumo e **de que lado ele roda** — informação que o pack do
cliente precisa e que a variável de ambiente não carrega.

## 4. O pack do cliente deixa de fora o que o cliente não roda

**Onde no código:** `internal/mrpack/mrpack.go`

Um `.mrpack` com um mod de servidor dentro quebra a importação de quem
instala. Por isso o pack sai filtrado por `client_side`, e plugin de Paper
nunca entra.

Mod do **CurseForge** também fica de fora, por outro motivo: o `.mrpack`
carrega URLs de download, e a licença do CurseForge não permite redistribuir
os arquivos assim. O painel diz isso na tela em vez de gerar um pack quebrado.

A versão do loader entra em `dependencies`. Para Fabric ela vem do
`meta.fabricmc.net`; para Forge e NeoForge o pack sai sem fixar o loader e o
launcher pergunta na hora de importar — resolver isso exigiria falar com mais
dois serviços de versão, e o ganho não paga por enquanto.

## 5. CurseForge é opcional e a chave é de cada instalação

**Onde no código:** `internal/curseforge/`, `internal/store/settings.go`

O Modrinth tem API aberta; o CurseForge exige chave. Em vez de deixar o
projeto preso a uma chave nossa, cada instalação põe a sua em Configurações.
A chave fica no banco, vai para o container como `CF_API_KEY` e **nunca volta
para a tela** — a interface só aprende se existe uma ou não.

## 6. O MCP só enxerga datapacks/ e config/

**Onde no código:** `internal/mcp/paths.go`

O MCP existe para montar datapack de história pelo chat, e isso pede escrita
em disco. Dar escrita solta na pasta do servidor seria dar `world/level.dat`
e `server.properties` para qualquer token.

As duas únicas raízes são `datapacks/` e `config/`. `datapacks/` é **mapeado
para dentro do mundo** (`<level>/datapacks/`), que é onde o Minecraft procura
— assim o chat escreve onde funciona sem que o resto do mundo fique exposto.
Caminho absoluto, `..` e link simbólico apontando para fora são recusados: o
caminho é normalizado e o ancestral mais profundo que existe é resolvido com
`EvalSymlinks` antes de conferir se ainda está dentro.

Cada ferramenta declara o escopo que exige: ler aceita o escopo menor,
qualquer coisa que muda estado pede `admin`.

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
| o token do pack vai na URL porque link de download não manda cabeçalho | `internal/web/mrpack.go` |
| User-Agent genérico nas chamadas ao Modrinth, sem nada de pessoal | `internal/modrinth/modrinth.go` |
| uma conexão só no SQLite (modernc não gosta de escrita concorrente) | `internal/store/store.go` |

Para o que é operação — como subir, como atualizar, onde fica cada coisa — o
lugar é o [README](../README.md).
