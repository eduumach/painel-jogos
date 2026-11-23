# painel-jogos

Painel web de servidores de jogo sob demanda. O servidor que ninguém está
usando fica desligado; quem quer jogar liga pelo painel — e no Minecraft o
servidor **acorda sozinho** quando um jogador da lista tenta entrar. Depois de
X minutos vazio, ele se desliga e grava no histórico por que desligou.

Um binário único em Go, sem PHP, sem MySQL, sem Redis, sem runtime de Node.
Em repouso o controlador ocupa **~7 MB** de RAM (`docker stats`) — contra as
centenas de MB de um Pterodactyl com painel, banco, fila e daemon.

**Fase 1: só Minecraft.** A arquitetura já é genérica (um template por jogo,
um motor por protocolo); Core Keeper e Don't Starve entram na fase 2.

---

## Índice

- [Como funciona](#como-funciona)
- [Subir o painel](#subir-o-painel)
- [Operação do dia a dia](#operação-do-dia-a-dia)
- [A interface](#a-interface)
- [Criar um servidor](#criar-um-servidor)
- [Wake-on-connect: por que foi feito à mão](#wake-on-connect-por-que-foi-feito-à-mão)
- [Segurança](#segurança)
- [Onde fica cada coisa](#onde-fica-cada-coisa)
- [Templates: acrescentar um jogo](#templates-acrescentar-um-jogo)
- [Mods](#mods)
- [Pack do cliente (.mrpack)](#pack-do-cliente-mrpack)
- [Servidor MCP](#servidor-mcp)
- [Tokens de API](#tokens-de-api)
- [Windows](#windows)
- [Desenvolvimento](#desenvolvimento)
- [Dados de demonstração](#dados-de-demonstração)
- [Plano da fase 2](#plano-da-fase-2)

---

## Como funciona

```
                    ┌──────────────────────────────────────────┐
  navegador ───────▶│  :8099   painel web (React embutido)     │
  (LAN/Tailscale)   │          API JSON + SSE                  │
                    │                                          │
  jogador  ────────▶│  :25565  gateway TCP                     │
  (Minecraft)       │          ├─ dormindo?  responde o MOTD    │
                    │          ├─ login na whitelist? acorda   │
                    │          └─ no ar? vira proxy            │
                    │                                          │
                    │  controlador (um binário Go)             │
                    │   ├─ SQLite: servidores, sessões, eventos│
                    │   ├─ laço 5s:  estado real no Docker      │
                    │   ├─ laço 20s: RCON `list` + RAM          │
                    │   ├─ laço 30s: desliga o que está vazio   │
                    │   └─ log do container: joined/left        │
                    └───────────────┬──────────────────────────┘
                                    │ /var/run/docker.sock
                    ┌───────────────▼──────────────────────────┐
                    │ container do jogo (itzg/minecraft-server)│
                    │ sem porta publicada: só a rede do painel │
                    └──────────────────────────────────────────┘
```

Três pontos que explicam o resto do desenho:

1. **O container do jogo não publica porta no host.** Quem atende o jogador é
   o gateway do painel. É isso que permite responder "estou dormindo" com o
   servidor desligado, e é isso que mantém o RCON fora do alcance da internet.
2. **Pronto ≠ rodando.** O container fica "rodando" 30s a vários minutos antes
   de o mundo carregar. O painel só diz "no ar" quando o **RCON responde** —
   até lá a tela mostra "subindo…".
3. **Sessão de jogador vem de duas fontes.** O log do container dá o horário
   exato (`joined/left the game`); o `list` do RCON a cada 20s é a rede de
   segurança que conserta qualquer sessão torta. As duas escrevem pelo mesmo
   caminho idempotente, então não brigam.

## Subir o painel

Não existe arquivo de configuração. Não existe passo de copiar exemplo nem de
gerar hash de senha na mão.

```sh
make up
```

Abra **http://localhost:8099** (ou o IP da máquina na LAN / no Tailscale). Na
primeira vez a tela pede para **definir a senha do painel** — e é só isso.
Enquanto não houver senha, o painel não aceita mais nada, e só deixa definir a
senha de `127.0.0.1`, da LAN ou do Tailscale: sem isso, a primeira máquina da
rede a achar a porta viraria dona do seu Docker.

`restart: unless-stopped` no `compose.yml` faz o painel voltar depois de
reboot (o `docker.service` já sobe no boot). **Não há unit de systemd de
propósito**: um `systemd --user` ainda precisaria de `loginctl enable-linger`
para subir sem sessão aberta, e seriam dois mecanismos competindo pelo mesmo
container.

### Sem Docker Compose, direto no binário

```sh
make build
./bin/painel                       # :8099, dados em ~/.local/share/painel-jogos
./bin/painel --port 9000 --data /mnt/hd/jogos/painel
./bin/painel help
```

## Operação do dia a dia

| o que | comando |
|---|---|
| subir | `make up` |
| **atualizar** (rebuild + trocar container) | `make rebuild` |
| parar o painel | `make down` |
| reiniciar só o painel | `make restart` |
| ver o log | `make logs` |
| estado de tudo | `make status` |
| RAM do painel e dos jogos | `make stats` |
| abrir o banco | `make db` |
| rodar os testes | `make test` |

`make down` **não derruba os servidores de jogo**: eles continuam no ar e,
quando o painel volta, ele reconcilia as sessões pelo `list` do RCON em vez de
deixar sessão aberta para sempre.

> `docker compose up -d --build` às vezes não troca o container mesmo com
> imagem nova. Por isso "atualizar" é `make rebuild`, que usa
> `--force-recreate`.

## A interface

A tela é sobre **o jogo**, não sobre a máquina: o servidor está acordado? quem
está jogando? dá para entrar agora? Um painel de container mostra gráfico de
CPU e console; aqui o card responde essas três perguntas antes de qualquer
outra coisa.

| o que | como é |
|---|---|
| estado | dormindo respira devagar, acordando pulsa, no ar fica firme — dá para ler sem ler o texto |
| ligar | mostra as **fases de verdade** lidas do log: preparando → baixando mods → carregando o mundo (com %) → pronto para entrar, com o tempo de cada uma |
| ação principal | uma só por estado: dormindo → **Ligar**; no ar → **Desligar**, e com gente dentro ele pede confirmação dizendo quantos são |
| quem está jogando | a carinha do skin (buscada pelo painel, guardada em disco) mais o nick |
| histórico | uma **linha do tempo** em português: "21:08 ligou · 21:09 Edu entrou · 22:14 desligou". O log cru fica recolhido no fim |
| busca | `Ctrl+K` (ou `/`) abre a busca de servidor; Enter abre |
| celular | barra de abas flutuante no alcance do polegar, e a ação principal numa barra própria acima dela |
| aparência | **Ajustes → aparência**: tema automático/claro/escuro e dois jeitos de ícone (traço ou pixel) |

Jargão fica atrás do nome em português: "senha de administração do servidor
(RCON)", "quem pode jogar (whitelist)", "mensagem na lista do Minecraft
(MOTD)". No código, na API e no MCP os termos técnicos continuam como são.

O diagnóstico que originou esse trabalho, com as medições de contraste e a
lista do que foi corrigido, está em
[docs/AUDITORIA-UI.md](docs/AUDITORIA-UI.md).

## Criar um servidor

Pela tela: **Novo servidor** → escolher o jogo → preencher → criar. Os campos
do formulário vêm do arquivo de template, não do código.

Criar **não liga nada**: o servidor nasce dormindo, a pasta de dados é criada
vazia e o container só aparece na primeira vez que ele subir. A senha do RCON
é gerada pelo painel e guardada no banco; ela só aparece se você clicar em
"ver".

A whitelist é **obrigatória** na criação. Não é burocracia: é ela que decide
quem consegue acordar o servidor, e a porta do jogo fica aberta para a
internet.

### Portas

O `compose.yml` publica `25565-25570`. Dá para criar vários servidores sem
editar arquivo nenhum. Fora dessa faixa o painel avisa na tela que a porta não
está publicada, em vez de deixar o jogador descobrir sozinho que não conecta.

## Wake-on-connect: por que foi feito à mão

> Versão curta abaixo; o registro completo da decisão, com o que ela custa,
> está em [`docs/DECISOES.md`](docs/DECISOES.md).

Pesquisei as duas opções prontas antes de escrever qualquer coisa. As duas são
mantidas (novembro de 2026):

| | situação |
|---|---|
| [`timvisee/lazymc`](https://github.com/timvisee/lazymc) | ativo, ~887 ★, último push jul/2026 |
| [`joesturge/lazymc-docker-proxy`](https://github.com/joesturge/lazymc-docker-proxy) | ativo, ~93 ★, último push nov/2026 |

**Escolhi implementar no próprio controlador.** Os motivos, em ordem de peso:

1. **Conflito de dono do ciclo de vida.** O `lazymc-docker-proxy` diz, na
   própria documentação, que o container do jogo deve usar `restart: no` e ser
   "managed solely by the lazymc container". Mas aqui o dono do ciclo de vida
   é o painel: ele tem os botões, o cronômetro de inatividade, a carência, o
   "sempre ligado" e o histórico. Dois processos decidindo quando ligar e
   desligar o mesmo container é briga garantida — e o cronômetro de
   inatividade viraria ficção.
2. **Duas fontes de verdade.** A configuração do lazymc vive em *labels* do
   container; a nossa vive no banco e se edita pela tela. Manter os dois em
   sincronia é trabalho recorrente sem retorno.
3. **Custo zero contra um container por servidor.** O gateway é uma goroutine
   com um `net.Listener`. O lazymc seria um container a mais por grupo de
   servidores, com RAM e ciclo de vida próprios.
4. **Precisamos do nome do jogador no momento do login.** O pacote de login
   traz o nick, e é com ele que decidimos se vale acordar. Se o lazymc
   estivesse na frente, essa decisão (e o registro de quem tentou) ficaria
   fora do nosso alcance.
5. **A superfície de protocolo é pequena e estável.** Handshake, Server List
   Ping, ping/pong e o Disconnect do login não mudam desde a 1.7. São ~200
   linhas em `internal/mcproto`, com testes.

**O que isso custa, declarado:** o gateway é o único caminho de entrada, então
com o painel fora do ar ninguém conecta (os servidores que já estão no ar
continuam rodando, mas a porta não é atendida). E o servidor de Minecraft vê o
IP do painel, não o do jogador — o mesmo efeito colateral que o lazymc tem sem
proxy protocol.

## Segurança

A porta 25565 vai ficar aberta no roteador, então ela leva varredura da
internet o dia inteiro. As regras:

- **Server List Ping nunca liga nada.** Qualquer bot faz esse ping; ele só
  recebe o MOTD de "dormindo". Testado.
- **Só o pacote de login acorda o servidor**, e **só se o nome estiver na
  whitelist**. Quem não está recebe uma recusa educada e nada sobe. Testado.
- **Whitelist vazia = ninguém acorda e ninguém entra.** De propósito.
- **Carência entre acordadas** (2 min): quem fica insistindo não consegue
  ligar e desligar a máquina em loop.
- **Toda tentativa recusada vai para o histórico** com nome, IP e motivo.
- O servidor roda com `online-mode=true` e `enforce-whitelist=true`, e a
  whitelist do painel é escrita no `whitelist.json` dele. Mexer na whitelist
  com o servidor no ar aplica na hora, por RCON, sem reiniciar.
- **O RCON nunca escuta para fora**: o container do jogo não publica porta
  nenhuma, o RCON só existe dentro da rede `painel-jogos`.
### A porta do painel

A 8099 **pode** acabar na internet (foi o que aconteceu quando o Edu
encaminhou a porta no roteador para um amigo configurar mods). O painel
assume isso:

- **A tela de senha conta as tentativas por endereço.** Até três erros a
  resposta é imediata; depois disso a resposta demora cada vez mais; no quinto
  erro o endereço fica **1 minuto** de castigo (`429` com `Retry-After`).
  Passado o castigo as tentativas voltam; quem errar tudo de novo pega o
  dobro, e assim por diante até o teto de **15 minutos**. **Acertar a senha
  zera tudo**, e cada bloqueio vira linha na Atividade. É por
  endereço: ninguém tranca o Edu errando a senha de outro lugar.
- **Modo “só rede local”** (Ajustes → *quem pode abrir o painel*), desligado
  por padrão: ligado, o painel recusa com `403` qualquer requisição que não
  venha de `127/8`, `10/8`, `172.16/12`, `192.168/16`, da faixa do Tailscale
  (`100.64/10`) ou de IPv6 local — antes de chegar em qualquer rota. É a
  tranca que continua valendo quando alguém esquece a porta aberta no
  roteador. O painel não deixa ligar a tranca de fora da rede, para ninguém se
  trancar do lado de fora.
- **Aviso na tela** quando o acesso vem de fora dessas faixas: "este painel
  está sendo acessado pela internet", com link para o ajuste. É informação,
  não bloqueio.
- **Cookie de sessão** `HttpOnly`, `SameSite=Lax` e `Secure` quando a conexão
  é https (atrás de um proxy local que diga `X-Forwarded-Proto: https`).
  Resposta de API vai com `Cache-Control: no-store`, e toda resposta leva
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` e
  `X-Frame-Options: DENY`.
- **A senha só pode ser definida de perto**: a primeira configuração exige
  rede local, loopback ou Tailscale, mesmo com a porta aberta.

**Limite conhecido, que não dá para resolver no proxy:** no estágio de login o
nome ainda não foi verificado com a Mojang (a autenticação vem depois do
handshake). Então alguém que saiba um nick da whitelist consegue *acordar* o
servidor — mas **não consegue entrar**, porque o servidor autentica de verdade
e tem whitelist. O estrago possível é o servidor subir sem ninguém usar, e aí
o auto-desligar o derruba de novo em poucos minutos. Quem quiser fechar isso
de vez tem que tirar a porta da internet e usar só Tailscale.

## Onde fica cada coisa

| o que | onde |
|---|---|
| banco (servidores, sessões, eventos, tokens, senha) | `<dados>/painel.db` |
| mundos | `<dados>/servidores/<id>/` |
| painel web | `:8099` |
| portas de jogo | a faixa publicada no host (`--game-port-min`/`--game-port-max`, padrão `25565`–`25570`) |
| rede docker | `painel-jogos` |
| container do painel | `painel-jogos` |
| container de um jogo | `painel-<id>` |

`<dados>` é o que você passar em `--data`. Sem flag, o padrão é
`~/.local/share/painel-jogos` (Linux) ou `%LOCALAPPDATA%\painel-jogos`
(Windows). Numa máquina com HD separado, aponte para o HD grande: é lá que os
mundos crescem. A instalação de exemplo deste repositório (`compose.yml`) usa
`/home/edu/hd/jogos/painel`.

> **A pasta de dados é montada no mesmo caminho dentro e fora do container**, e
> isso não é capricho: quem resolve o caminho de um *bind* é o daemon do
> Docker, que vive no host. Se o painel visse os mundos por outro caminho,
> criaria container apontando para pasta errada.

**O painel nunca apaga pasta de dados.** Remover um servidor apaga o cadastro e
o container, e a resposta devolve o caminho que ficou — apagar mundo é na mão,
de propósito.

## Templates: acrescentar um jogo

Um template é **dado, não código**: um arquivo TOML em
`internal/templates/data/`, embutido no binário. Ele descreve a imagem, os
volumes, as variáveis de ambiente e **as perguntas que a tela faz**.

```toml
id = "minecraft"
name = "Minecraft (Java)"
engine = "minecraft"                # qual motor Go fala o protocolo
image = "itzg/minecraft-server:latest"
internal_port = 25565
wake_on_connect = true
player_discovery = ["rcon", "log"]

[[volume]]
source = "{data_dir}"               # pasta do servidor no host
target = "/data"

[env]
MEMORY = "{memory}"                 # marcadores resolvidos na criação
RCON_PASSWORD = "{rcon_password}"
WHITELIST = "{whitelist}"
ONLINE_MODE = "TRUE"

[[field]]
key = "version"
label = "Versão do Minecraft"
type = "text"
default = "1.21.4"
env = "VERSION"                     # resposta vira variável de ambiente
```

Cada campo manda a resposta para **`env`** (variável do container) ou
**`attribute`** (campo do próprio servidor: `name`, `memory`, `game_port`,
`idle_minutes`, `whitelist`…).

O ambiente fixo fica **no template**, nunca copiado para o banco: assim uma
correção no template passa a valer para os servidores que já existem.

O que ainda precisa de Go é o **motor** — o pedaço que fala o protocolo do jogo
(saber se está pronto, ler jogadores, acordar ao conectar). Hoje só existe o
motor `minecraft`; um template que peça outro motor é recusado com mensagem
clara, em vez de subir um servidor que o painel não sabe acompanhar.

## Tokens de API

Para o que não é navegador (scripts, o cliente de um amigo, o servidor MCP da
fase 2): **Configurações → tokens de acesso**. São nomeados, revogáveis e têm
escopo:

| escopo | pode |
|---|---|
| `pack` | só baixar o `.mrpack` de um servidor (é o link que se manda para a galera) |
| `read` | ver estado, jogadores, logs |
| `operate` | o acima + ligar, desligar, reiniciar |
| `admin` | tudo, inclusive criar e remover servidor |

```sh
curl -H "Authorization: Bearer pj_..." http://localhost:8099/api/servers
```

O painel guarda só o hash; o valor aparece uma vez, na criação.

## Windows

```sh
make exe     # dist/painel-jogos-windows-amd64.exe  (PE32+, ~14 MB)
```

Binário único, sem cgo (o driver de SQLite é Go puro) e com o frontend
embutido. Precisa de **Docker Desktop com WSL2** rodando; se o Docker não
responder, o painel diz isso em português em vez de cuspir stack trace. O
endereço do Docker sai de `DOCKER_HOST` quando existe, então o
`npipe:////./pipe/docker_engine` do Windows funciona sem mudar código.

A RAM que a tela mostra vem do **daemon do Docker** (`docker info`), não de
`/proc/meminfo`: no Windows isso devolve a memória da VM do WSL, que é o teto
real de um servidor de jogo ali. A dica do campo de RAM diz isso, e quem
quiser mais mexe no `.wslconfig`. Se o Docker não responder, a tela esconde o
indicador em vez de mostrar zero.

Testar de verdade no Windows ainda está pendente — aqui só se confirmou que o
arquivo sai e que é PE32+.

## Mods

Aba **Mods** no detalhe do servidor. Ela só liga quando o tipo do servidor
aceita mod — `FABRIC`, `FORGE`, `NEOFORGE`, `QUILT` (mods) ou `PAPER`,
`SPIGOT`, `PURPUR` (plugins). Em `VANILLA` a aba explica o que trocar.

A busca é no **Modrinth** (aberta, sem chave) e já vem filtrada pelo loader e
pela versão do servidor. Cada resultado mostra se o mod é de cliente, de
servidor ou dos dois — e é isso que decide o que vai para o pack dos
jogadores.

Juntar e tirar mod só mexe no banco. **Aplicar** escreve
`MODRINTH_PROJECTS` com `MODRINTH_DOWNLOAD_DEPENDENCIES=required` e
**recria o container**. Se o servidor estava no ar, ele volta ao ar — e o
painel só diz que acabou depois que o RCON responde. Se estava dormindo,
continua dormindo e a tela avisa que os mods vêm no próximo start.

Se o container morrer durante o download, a aba mostra o motivo em vermelho,
traduzido, e o histórico registra. O caso mais comum é uma dependência que só
tem versão **beta** para aquela versão do jogo: o toggle **"aceitar versões
beta de mod"**, na mesma aba, resolve.

A pasta `mods/` é refeita a cada aplicação (`REMOVE_OLD_MODS`), então ela
termina sempre com a lista atual e nunca acumula jar de uma tentativa que
falhou. Em compensação, `.jar` posto na mão ali some na próxima aplicação.

Em vez da lista manual dá para apontar um **modpack inteiro** do Modrinth, o
que troca o tipo para `MODRINTH` e usa `MODRINTH_MODPACK`.

> Mod de Fabric/Forge **também precisa estar no cliente de quem joga**, na
> mesma versão de jogo e de loader. Plugin de Paper é só no servidor. A tela
> diz isso em cada caso.

### CurseForge

O Modrinth funciona de imediato. O CurseForge exige **uma chave de API por
instalação**: pegue a sua em `console.curseforge.com` e cole em
**Configurações → chave do CurseForge**. Com a chave, a busca ganha o botão
CurseForge e o painel passa `CURSEFORGE_FILES` + `CF_API_KEY` para o
container.

Mod do CurseForge **não entra no `.mrpack`**: a licença deles não permite
redistribuir o arquivo por link.

## Pack do cliente (.mrpack)

Na aba Mods, **Baixar pack do cliente (.mrpack)** gera o zip com
`modrinth.index.json`, cada mod por URL e hash, na mesma versão de jogo e
loader do servidor. O que roda só no servidor fica de fora — um mod de
servidor dentro do pack quebra a importação de quem instala.

**Link para a galera** cria um token de escopo `pack`: ele só serve para
baixar aquele pack, é o único lugar onde o token vai na URL (um link aberto
no navegador não manda cabeçalho), e dá para revogar em Configurações.

O pack importa no Modrinth App, no Prism e no ATLauncher.

## Servidor MCP

O painel expõe um servidor MCP em `/mcp` (HTTP streamable), no mesmo binário,
autenticado por token. Para registrar num Claude Code:

```sh
claude mcp add --transport http painel-jogos \
  http://IP-DA-MAQUINA:8099/mcp \
  --header "Authorization: Bearer pj_SEU_TOKEN_AQUI"
```

O token sai de **Configurações → tokens de acesso**. O escopo manda:

| escopo | ferramentas |
|---|---|
| `read` | `list_servers`, `server_status`, `search_mods`, `list_mods`, `export_mrpack`, `read_file`, `read_logs` |
| `operate` | o acima + `start_server`, `stop_server` |
| `admin` | tudo + `add_mod`, `remove_mod`, `apply_mods`, `write_file`, `rcon` |

`read_file` e `write_file` só enxergam **`datapacks/`** e **`config/`**.
Caminho absoluto, `..` e link simbólico para fora são recusados, e `world/`
cru está fora do alcance — `datapacks/` é mapeado para dentro do mundo, que é
onde o Minecraft procura. É isso que deixa montar datapack de história pelo
chat e dar `/reload` por RCON em seguida.

## Padrão do projeto: código em inglês, interface em português

Regra deste repositório, e de tudo que vier depois:

- **O código é todo em inglês**: pacote, arquivo, tipo, função, variável,
  coluna de tabela, rota de API, chave de JSON, chave de log e mensagem de
  commit.
- **A interface é toda em português**: rótulo, botão, mensagem de erro na
  tela, MOTD, README e relatório. O jogador e o Edu nunca leem inglês.
- **Sem comentário que descreve o que a linha faz.** Sobrevive só o
  comentário que explica um *porquê* que o código não consegue dizer, e só
  enquanto couber em uma ou duas linhas — a pegadinha do `STOP_DURATION` do
  itzg, o contexto da escuta que não pode ser o da requisição HTTP, o `]: `
  no parse de log.
- **Explicação longa de desenho vai para [`docs/DECISOES.md`](docs/DECISOES.md)**,
  não para o meio do código. É lá que está, por extenso, por que o
  wake-on-connect é nosso e não do lazymc, e por que só o login de quem está
  na whitelist acorda o servidor. No código fica, no máximo, uma linha
  apontando para lá.
- **Sem doc comment de símbolo exportado.** Isto é uma aplicação, não uma
  biblioteca publicada: ninguém vai ler `go doc` disto.

Onde os dois idiomas se encontram, a tradução fica na borda: os estados
(`stopped`, `starting`, `running`, `stopping`) e os tipos de evento
(`started`, `login_refused`, …) são valores em inglês no banco e na API, e
viram "dormindo", "subindo", "login recusado" na tela.

> Isso vale para os comentários também, então o projeto abre mão da convenção
> de doc comment do Go (`// Foo faz ...` em cada símbolo exportado). Foi
> decisão explícita, não esquecimento.

## Desenvolvimento

Nada é instalado na máquina: Go e Node rodam em container.

```sh
make check       # gofmt + go vet + tsc + go test
make test        # só os testes
make test-ui     # dirige a tela num chromium, contra o painel no ar
make web-dev     # vite dev na 5180, com proxy para a API na 8099
make build       # bin/painel (Linux)
make exe         # dist/*.exe (Windows)
```

```
cmd/panel             main, comandos (serve, seed, version)
internal/options      porta e pasta de dados (flag/ambiente, padrão por SO)
internal/model        o que é um servidor de jogo
internal/templates    templates (TOML embutido) → spec de container
internal/store        SQLite: servers, sessions, events, tokens, settings
internal/dockersvc    Docker pelo socket: criar, ligar, parar, recriar, logs
internal/rcon         protocolo Source RCON
internal/mcproto      o pedaço do protocolo do Minecraft usado pelo gateway
internal/games        um motor por jogo (hoje: minecraft)
internal/manager      o cérebro: estado, sessões, inatividade, whitelist
internal/gateway      escuta as portas de jogo (implementa manager.PortKeeper)
internal/web          API JSON, SSE, autenticação, frontend embutido
web/                  Vite + React + TypeScript + Tailwind
tools/mcping.py       cliente mínimo de Minecraft, para testar o gateway
tools/screenshots/    chromium headless que tira as imagens de docs/
tools/uitest/         teste de interface: criar, remover e criar na mesma porta
docs/DECISOES.md      por que o painel é do jeito que é
docs/RELATORIO-FASE1.md  o que foi entregue na fase 1, com as saídas dos testes
```

A lógica mora nos pacotes internos e os handlers HTTP são cascas finas. Isso é
de propósito: o servidor MCP da fase 2 vira outra casca sobre a mesma lógica,
sem duplicar nada.

### Testar o gateway sem um cliente de Minecraft

```sh
./tools/mcping.py status localhost 25565          # lê o MOTD
./tools/mcping.py login  localhost 25565 Edu      # tenta entrar
./tools/mcping.py login  localhost 25565 Edu 769  # com protocolo 1.21.4
```

## Dados de demonstração

> **Não rode isto no painel que está no ar.** É ferramenta de desenvolvimento,
> para quando a gente for mexer em tela de novo e precisar ver a interface
> cheia sem esperar semanas de uso. O painel de verdade mostra só o que é real.

Para olhar a interface preenchida:

```sh
make seed          # 4 servidores, 8 jogadores, 5 semanas de sessões
make seed-clear    # apaga só o que é de demonstração
```

Os servidores de demonstração são **marcados** (id com prefixo `demo-` e uma
flag no banco): o controlador nunca encosta no Docker por causa deles, e os
botões ficam desabilitados. `make seed-clear` filtra pelo prefixo e não toca
em dado real — tem teste para isso (`TestDeleteDemoLeavesRealData`).

## O que ainda não foi feito

### Migrar os mundos que já existem
`~/hd/jogos/minecraft` (37G), `~/hd/jogos/mine` (8G), `~/hd/jogos/dont-starve`
(3,9G) e os dados do PufferPanel antigo. **Só depois de backup e do "ok" do
Edu.** Até aqui ninguém encostou neles.

### Core Keeper e Don't Starve Together
Um arquivo de template para cada, mais um motor para o protocolo deles.
Atenção: os dois usam UDP, então o wake-on-connect por proxy TCP não se
aplica igual — para eles o caminho provável é só "ligar pelo painel" na
primeira versão.

### Mods
- Escolher mods já na tela de criação do servidor, não só depois.
- Fixar a versão de cada mod (hoje o itzg pega a mais nova que serve).
- Fixar a versão do loader no `.mrpack` para Forge e NeoForge.

### Outros
Backup automático com retenção, comando no Discord, e gráfico de uso por dia.
