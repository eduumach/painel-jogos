# Fase 1 — painel de jogos sob demanda (Minecraft)

**Está no ar no dragon agora**, subindo sozinho depois de reboot.

| | |
|---|---|
| painel | **http://192.168.24.150:8099** (LAN) · **http://100.64.242.108:8099** (Tailscale) |
| porta do jogo | **25565** (faixa publicada: 25565–25570) |
| senha | definida pelo Edu na própria tela, às 21:16 — ver "decisões" |
| dados | `/home/edu/hd/jogos/painel/` (HD grande) |
| código | branch `fase1-minecraft`, 4 commits, sem remote |

Para o `jogo.dudu`: aponte para **192.168.24.150:8099** (ou o IP Tailscale).
Eu não encostei em Pi-hole, Caddy, firewall nem roteador.

---

## 1. O que está funcionando

Tudo abaixo foi rodado de verdade no dragon. As saídas reais estão na
seção 2.

| funcionalidade | situação |
|---|---|
| Lista de servidores com estado real lido do Docker | ✅ |
| Estados parado / subindo / no ar / parando | ✅ "no ar" só quando o RCON responde |
| Uptime, RAM em uso, jogadores online | ✅ |
| Botões ligar / desligar / reiniciar com progresso | ✅ |
| Jogadores por RCON `list` a cada 20s | ✅ |
| Jogadores pelo log (`joined`/`left the game`) | ✅ código testado; **falta um cliente de Minecraft de verdade** (seção 5) |
| Sessões no SQLite (servidor, jogador, entrou, saiu, duração) | ✅ |
| Quem está online agora, histórico, total por jogador em 7/30 dias | ✅ |
| Fecha sessão quando o servidor cai com gente dentro | ✅ |
| Reconcilia pelo RCON quando o controlador reinicia | ✅ testado ao vivo |
| Auto-desligar por inatividade, com motivo no histórico | ✅ testado ao vivo |
| Carência depois de ligar | ✅ testada ao vivo |
| "Sempre ligado" por servidor | ✅ |
| Logs do container na tela, com atualização | ✅ |
| Wake-on-connect com MOTD de "dormindo" | ✅ testado ao vivo |
| Senha única no painel (bcrypt) + cookie | ✅ |
| Criar servidor pela tela, a partir de template | ✅ |
| Whitelist editável, aplicada por RCON sem reiniciar | ✅ |
| Tokens de API com escopo | ✅ |
| `.exe` de Windows | ✅ gera e é PE32+; **não testado rodando no Windows** |

O painel e os servidores de jogo rodam **sem `sudo`** e **sem root dentro do
container** (`user: 1000:1000` + grupo `docker`).

---

## 2. Saídas reais dos testes

### 2.1 Primeira execução — sem arquivo de configuração

```
msg="painel-jogos iniciando" versao=fase1 sistema=linux/amd64 porta=8099 dados=/home/edu/hd/jogos/painel
msg="docker ok" versao=28.3.2
msg="primeira execução: abra o painel no navegador para definir a senha" endereco=http://localhost:8099
msg="painel no ar" endereco=http://0.0.0.0:8099
```

```
$ curl -s http://127.0.0.1:8099/api/eu
{"autenticado": false, "configurado": false, "pode_configurar": true, "versao": "fase1"}

$ curl -s -o /dev/null -w "%{http_code}" http://127.0.0.1:8099/api/servers
503                      # sem senha definida, nada mais responde
```

O Edu definiu a senha pelo navegador, pelo Tailscale — o painel registrou:

```
msg="painel configurado: senha definida" remoto=100.64.242.108:53296
```

### 2.2 Criar servidor pelo template (validação inclusa)

```
$ POST /api/servers  {"template":"minecraft","respostas":{"nome":"Sem Lista","whitelist":""}}
{"erro":"o campo \"whitelist\" (Quem pode jogar (whitelist)) não pode ficar vazio"}

$ POST /api/servers  ... "tipo":"MINETEST" ...
{"erro":"campo \"tipo\" (Tipo de servidor): \"MINETEST\" não está entre as opções
         (VANILLA, PAPER, FABRIC, FORGE, NEOFORGE)"}

$ POST /api/servers  ... (válido)                                       -> 201
  id: mc-teste
  pasta_dados: /home/edu/hd/jogos/painel/servidores/mc-teste
  porta_jogo: 25565   porta_publicada: True   wake_on_connect: True
  whitelist: ['Edu', 'Rafa']
  env: {'DIFFICULTY':'normal','MAX_PLAYERS':'10','MOTD':'Minecraft do dragon',
        'TYPE':'VANILLA','VERSION':'1.21.4'}

msg="gateway escutando" servidor=mc-teste porta=25565 wake_on_connect=true whitelist=2
msg="servidor criado" servidor=mc-teste template=minecraft pasta=/home/edu/hd/jogos/painel/servidores/mc-teste
```

### 2.3 Wake-on-connect — as três situações

```
########## 1. Server List Ping (o que todo bot da internet faz) ##########
versão   : dormindo
MOTD     : §b§lDormindo§r §7— entre para ligar o servidor
pong     : ok (0x1234)
tempo    : 3 ms
  estado: parado | container_existe: False      <-- NÃO ligou nada

########## 2. login de quem NÃO está na whitelist ##########
recusado depois de 0.2s:
  Você não está na lista de quem pode jogar neste servidor.
  Peça para o dono te adicionar.
  estado: parado | container_existe: False      <-- NÃO ligou nada

########## 3. login de quem ESTÁ na whitelist ##########
início: 00:24:17
recusado depois de 25.1s:
  O servidor está ligando — isso leva cerca de um minuto.
  Entre de novo em alguns segundos.
fim:    00:24:43

msg="gateway: acordando servidor" servidor=mc-teste jogador=Edu remoto=10.0.2.1
msg="servidor ligado" servidor=mc-teste motivo="login de Edu (10.0.2.1)"
msg="servidor pronto" servidor=mc-teste            # 29s depois
```

Com o servidor **no ar**, o gateway sai da frente e vira proxy:

```
$ ./tools/mcping.py status 127.0.0.1 25565
versão   : 1.21.4          <-- resposta do servidor de verdade
MOTD     : Minecraft do dragon
jogadores: 0/10

$ ./tools/mcping.py login 127.0.0.1 25565 Edu 769
chegou Encryption Request depois de 0.0s
  => o gateway costurou a conexão com o servidor de verdade
```

E, enquanto está subindo, o MOTD muda:

```
versão   : ligando
MOTD     : §e§lLigando…§r §7espere alguns segundos e entre
```

### 2.4 Whitelist chegando no servidor

```
$ docker exec painel-mc-teste rcon-cli whitelist list
There are 2 whitelisted player(s): Edu, Rafa

$ cat .../servidores/mc-teste/whitelist.json
[{"name":"Edu","uuid":"06435b91-..."},{"name":"Rafa","uuid":"7edb57fc-..."}]

$ grep ... server.properties
enforce-whitelist=true
online-mode=true
white-list=true
enable-rcon=true
server-port=25565        # interno: o container não publica porta nenhuma
pause-when-empty-seconds=0
```

### 2.5 Carência e auto-desligar

```
container iniciado em: 2026-11-23T00:25:54Z     carência 5 min | inatividade 1 min
00:27:38  estado=no_ar uptime=104s  vazio_ha=0s  jogadores=0
00:28:38  estado=no_ar uptime=164s  vazio_ha=0s  jogadores=0
00:29:38  estado=no_ar uptime=224s  vazio_ha=0s  jogadores=0
          ^ passou de 1 min vazio e NÃO desligou: a carência está segurando

msg="desligando por inatividade" servidor=mc-teste vazio_ha=1m0s
msg="servidor desligado" servidor=mc-teste motivo="inatividade: vazio há 1m0s (limite de 1 min)"
```

E o mundo foi salvo direito antes de morrer:

```
[21:32:11] ThreadedAnvilChunkStorage: All dimensions are saved
mc-server-runner  Done
exit code: 0
```

### 2.6 Histórico que o painel gravou

```
00:16:44  painel_configurado           senha definida de 100.64.242.108:53296
00:20:39  criado           mc-teste  do template "minecraft", pasta .../servidores/mc-teste
00:20:47  login_recusado   mc-teste  Herobrine de 10.0.2.1 — fora da whitelist
00:20:47  wake_on_connect  mc-teste  login de Edu (10.0.2.1)
00:20:48  container_criado mc-teste  itzg/minecraft-server:latest em .../mc-teste
00:20:48  ligado           mc-teste  login de Edu (10.0.2.1)
00:21:39  pronto           mc-teste  servidor aceitando jogadores
00:23:11  desligado        mc-teste  pedido pelo painel
00:24:17  wake_on_connect  mc-teste  login de Edu (10.0.2.1)
00:25:54  reiniciado       mc-teste  pedido pelo painel
00:26:26  pronto           mc-teste  servidor aceitando jogadores
00:32:12  desligado        mc-teste  inatividade: vazio há 1m0s (limite de 1 min)
```

### 2.7 Controlador reiniciando com o servidor de jogo no ar

```
msg="encerrando (sinal recebido)"
msg="painel-jogos iniciando" ...
msg="reconciliado: servidor no ar" servidor=mc-teste jogadores=[] sessoes_fechadas=0
msg="gateway escutando" servidor=mc-teste porta=25565 wake_on_connect=true whitelist=2

estado logo depois: no_ar | uptime 39s        <-- não voltou para "subindo"
container do jogo: restarts: 0                <-- não foi reiniciado junto
```

### 2.8 Tokens de API com escopo

```
GET  /api/servers        com token de escopo "ler"     -> 200
POST .../ligar              com o mesmo token             -> 403
   {"erro":"este token tem escopo \"ler\" e a operação pede \"operar\""}
token inventado                                           -> 401
token revogado                                            -> 401
```

### 2.9 Testes automatizados

```
$ make test
ok  painel-jogos/internal/dockersvc        # recriar container preserva o mundo
ok  painel-jogos/internal/gerente          # sessões pelo log, reconciliação
ok  painel-jogos/internal/jogos            # parse de log e de `list`
ok  painel-jogos/internal/mcproto          # varint, handshake, status, login
ok  painel-jogos/internal/modelo           # whitelist, validação
ok  painel-jogos/internal/store            # sessões, totais, tokens, demo
ok  painel-jogos/internal/templates        # template -> container
```

### 2.10 Consumo de RAM — o motivo de não usarmos Pterodactyl

```
$ docker stats --no-stream
NAME              MEM USAGE / LIMIT     CPU %
painel-jogos      5.0 MiB / 15.46GiB    0.00%     <-- em repouso
painel-jogos      8.4 MiB / 15.46GiB    0.00%     <-- com 5 servidores cadastrados
painel-mc-teste   1016 MiB / 15.46GiB   3.36%     <-- Minecraft 2G de heap, vazio
```

O RSS visto de dentro do processo é 18 MB (inclui o heap do Go já reservado);
o `docker stats`, que desconta cache de arquivo, mostra 5–8 MB. Em qualquer
uma das contas, **o controlador custa menos de 0,1% da RAM do dragon**.

Um Pterodactyl equivalente seria: PHP-FPM + nginx + MySQL + Redis + wings,
tranquilamente 600 MB a 1 GB antes de subir o primeiro servidor de jogo.

---

## 3. Wake-on-connect: o que escolhi e por quê

**Implementei no próprio controlador.** Pesquisei as duas opções prontas, e
as duas estão vivas (nov/2026): `timvisee/lazymc` (~887 ★, push jul/2026) e
`joesturge/lazymc-docker-proxy` (~93 ★, push nov/2026).

Não usei, principalmente por **conflito de dono do ciclo de vida**: a
documentação do `lazymc-docker-proxy` diz que o container do jogo deve usar
`restart: no` e ser "managed solely by the lazymc container". Só que aqui o
dono do ciclo de vida é o painel — ele tem os botões, o cronômetro de
inatividade, a carência, o "sempre ligado" e o histórico. Dois processos
decidindo quando ligar e desligar o mesmo container brigam, e o cronômetro de
inatividade vira ficção.

Os outros motivos: a configuração do lazymc vive em labels de container
(segunda fonte de verdade, fora do banco e da tela); seria um container a mais
por grupo de servidores; e, o mais importante para o seu caso, **o pacote de
login traz o nick do jogador** — é com ele que decidimos se vale acordar. Com
o lazymc na frente, essa decisão e o registro de quem tentou ficariam fora do
nosso alcance.

A superfície de protocolo necessária é pequena e congelada desde a 1.7
(handshake, Server List Ping, ping/pong, Disconnect do login): ~200 linhas em
`internal/mcproto`, com testes.

**O que isso custa, declarado:** o gateway é o único caminho de entrada, então
com o painel fora do ar ninguém conecta (quem já está jogando continua, mas
conexão nova não entra). E o servidor de Minecraft vê o IP do painel, não o do
jogador — mesmo efeito colateral que o lazymc tem sem proxy protocol.

---

## 4. Segurança, já que a 25565 vai para a internet

- **Server List Ping nunca liga nada.** Testado.
- **Só o pacote de login acorda**, e **só se o nick estiver na whitelist**.
  Testado.
- **Whitelist vazia = ninguém acorda e ninguém entra.** É obrigatória na
  criação do servidor.
- **Carência de 2 min entre acordadas**, para quem ficar insistindo não
  conseguir ligar/desligar a máquina em loop.
- **Toda tentativa recusada vai para o histórico** com nick, IP e motivo.
- `online-mode=true` e `enforce-whitelist=true` no servidor; a whitelist do
  painel vira o `whitelist.json` dele, e mexer na lista com o servidor no ar
  aplica na hora por RCON.
- **O RCON nunca escuta para fora**: o container do jogo não publica porta
  nenhuma, o RCON só existe dentro da rede `painel-jogos`. A senha é gerada
  pelo painel e guardada no banco.
- **O painel não vai para a internet**: só LAN e Tailscale.
- Enquanto o painel não tem senha, ele só aceita definir senha de loopback,
  LAN ou Tailscale — senão a primeira máquina da rede a achar a porta viraria
  dona do Docker do dragon.

**Limite que não dá para resolver no proxy, e o Edu precisa saber:** no
estágio de login o nick ainda não foi verificado com a Mojang (a autenticação
vem depois). Então quem souber um nick da whitelist consegue **acordar** o
servidor — mas **não consegue entrar**, porque o servidor autentica de verdade
e tem whitelist. O estrago possível é o servidor subir à toa, e aí o
auto-desligar o derruba em poucos minutos. Fechar isso de vez só tirando a
porta da internet e usando Tailscale.

---

## 5. O que ficou de fora

1. **Entrar com um cliente de Minecraft de verdade.** Não existe o jogo no
   dragon. Testei o gateway com um cliente mínimo que escrevi
   (`tools/mcping.py`), e testei o caminho das sessões com log real do
   servidor num teste automatizado — mas ninguém de carne e osso entrou ainda.
   **Peço ao Edu 2 minutos**: entrar de `192.168.24.150:25565` (ou do IP
   Tailscale) com o nick dele, jogar um pouco e sair. Isso fecha a última
   peça: `joined/left the game` virando sessão com horário exato. O nick "Edu"
   já está na whitelist.
2. **Rodar o `.exe` no Windows.** Ele é gerado e é PE32+ x86-64 (14 MB), mas
   só o amigo pode testar de verdade. A primeira execução no Windows ainda
   abre no navegador manualmente (não abre sozinho).
3. **Core Keeper e Don't Starve.** Fora do escopo da fase 1, como combinado.
   O `corekeeper.service` continua ativo e intocado.
4. **Migrar os mundos existentes.** Não encostei em nada: `~/hd/jogos/minecraft`
   (37G), `mine` (8G), `dont-starve` (3,9G) e `~/hd/mine/pufferpanel` (7,8G)
   estão do mesmo tamanho e com a mesma data. Criei um mundo novo de teste em
   `~/hd/jogos/painel/servidores/mc-teste` (119M).
5. **Backup automático, Discord, servidor MCP, mods pela tela.** Fase 2 — o
   plano está no README, e o desenho de hoje já contempla (variáveis de
   ambiente por servidor no banco, recriar container como operação de
   primeira classe com teste, tokens de API com escopo, lógica nos pacotes
   internos com handlers HTTP finos).

---

## 6. Decisões que são do Edu

1. **Trocar a senha do painel.** Ele definiu `@dmin123` na tela. Para uma
   coisa que controla o Docker do dragon e fica acessível pelo Tailscale, é
   fraca. Configurações → senha do painel troca em 10 segundos.
2. **Quanta RAM dar ao Minecraft.** Deixei 2G de heap no servidor de teste. O
   dragon tem 15,5G com ~9,5G livres, e o Core Keeper também come. Sugestão:
   4G se for jogar com uns 5 amigos em mundo grande; 2G está de bom tamanho
   para começar. Muda em Configurações do servidor (precisa recriar o
   container, o mundo não se perde).
3. **Versão e tipo do servidor.** Está em 1.21.4 VANILLA. Se a ideia é mod ou
   plugin, o tipo tem que mudar antes de o mundo crescer (PAPER para plugin,
   FABRIC/FORGE para mod).
4. **Whitelist.** Hoje tem "Edu" e "Rafa", que coloquei como exemplo no teste.
   Precisa virar a lista real antes de abrir a porta no roteador — e os nicks
   têm que ser os da conta Mojang, porque o servidor roda em online-mode.
5. ~~**Os dados de demonstração.**~~ Já removidos (ver seção 10): o painel no
   ar mostra só o `Minecraft de Teste`. O `make seed` continua existindo como
   ferramenta de desenvolvimento.
6. **Fuso do dragon.** O sistema está em UTC (`timedatectl` → `Etc/UTC`). Os
   containers eu coloquei em `America/Sao_Paulo`, então o log do Minecraft sai
   no horário de Brasília e o log do host sai em UTC. Se incomodar, dá para
   acertar o host — mas isso precisa de root.

---

## 7. Coisas que achei testando (e consertei)

Registro porque foram achadas rodando, não lendo código:

1. **O itzg matava a JVM no meio do save.** O `mc-server-runner` tem um
   timeout próprio de 60s e, no primeiro desligamento, apareceu
   `Took too long, so killing server process` com exit 255 — com o servidor
   parado em "Saving chunks". Isso é receita de mundo corrompido. Corrigido
   com `STOP_DURATION=240` e `PAUSE_WHEN_EMPTY_SECONDS=0` no template, e a
   carência do `docker stop` subiu para 300s. Depois disso:
   `All dimensions are saved` e exit 0.
2. **As escutas das portas de jogo herdavam o contexto da requisição HTTP**
   que criou o servidor. Como esse contexto morre junto com a resposta, o
   wake-on-connect desistia em 0,1s em vez de segurar o login por 25s.
3. **Faltava ler o Status Request** antes de responder o Server List Ping —
   o ping funcionava, mas o pong nunca chegava.
4. **Log de container sem TTY** vinha com o cabeçalho de multiplexação do
   Docker, aparecendo como lixo binário na tela.
5. **O template estava sendo copiado para o banco** na criação do servidor:
   além de vazar marcador cru (`{memoria}`) para a tela, congelava uma cópia
   que nunca mais receberia correção do template.
6. **A tela mostrava "vazio há 0s" durante a carência**, parecendo cronômetro
   travado; agora diz quanto falta para poder desligar.

---

## 8. Como operar

```sh
cd ~/projetos/painel-jogos          # ou o worktree da branch

make up          # subir
make rebuild     # atualizar (rebuild da imagem + trocar o container)
make down        # parar o painel (NÃO derruba os servidores de jogo)
make logs        # acompanhar o log
make status      # estado do painel e dos jogos
make stats       # RAM de tudo
make db          # abrir o SQLite
make test       # testes
make seed-clear # tirar os dados de demonstração
make capturas    # refazer os screenshots
make exe         # gerar o .exe de Windows
```

Sobe sozinho depois de reboot (`restart: unless-stopped`; o `docker.service`
já sobe no boot). **Não tem unit de systemd de propósito**: um `systemd --user`
precisaria de `loginctl enable-linger` e seriam dois mecanismos brigando pelo
mesmo container.

Onde fica cada coisa:

| o que | onde |
|---|---|
| banco (servidores, sessões, eventos, tokens, senha) | `/home/edu/hd/jogos/painel/painel.db` |
| mundos | `/home/edu/hd/jogos/painel/servidores/<id>/` |
| configuração | **não existe arquivo** — tudo no banco, pela tela |
| porta e pasta de dados | linha de comando, no `compose.yml` |

---

## 9. Screenshots

24 imagens em `docs/screenshots/`, em claro, escuro e largura de celular:

```
01-signin         primeira execução / login
02-servers        lista com os cartões e os botões
03-server         detalhe: estado, jogadores, whitelist, configurações, logs, sessões
04-players        online agora, totais de 7 e 30 dias, histórico
05-activity       tudo que o controlador fez e por quê
06-settings       servidores, senha do painel, tokens, dados da máquina
07-new-server     escolha do template
08-new-filled     formulário gerado a partir do template
```

Refazer: `PANEL_PASSWORD='...' make screenshots` (chromium headless em container,
não instala nada no dragon).

---

## 10. Refatoração: código em inglês (23/11)

Depois da fase 1 entregue, o Edu definiu o padrão do projeto e eu apliquei em
todo o código. **Nada de comportamento mudou** — é o mesmo programa, outro
idioma por dentro.

- **Código todo em inglês**: pacotes (`gerente`→`manager`, `jogos`→`games`,
  `modelo`→`model`, `opcoes`→`options`, `telas`→`screens`,
  `componentes`→`components`), tipos, funções, variáveis, colunas do banco,
  rotas da API, chaves de JSON e de log, alvos do Makefile e subcomandos do
  binário (`servir`→`serve`, `semear`→`seed`, `--porta`→`--port`,
  `--dados`→`--data`).
- **Interface toda em português**, como antes: rótulo, botão, mensagem de
  erro, MOTD, README e este relatório.
- **709 comentários viraram ~12.** Sobreviveram só os que explicam um
  *porquê* que o código não diz: a pegadinha do `STOP_DURATION` do itzg, o
  motivo de não usar lazymc, o contexto que a escuta não pode herdar da
  requisição HTTP, o porquê de o ambiente do template não ser copiado para o
  banco. O resto virou seção de README.

### Migração do banco

As tabelas e colunas foram renomeadas (`servidores`→`servers`,
`sessoes`→`sessions`, `eventos`→`events`, `ajustes`→`settings`, e todas as
colunas), então o painel ganhou uma migração que roda sozinha na primeira
abertura: estaciona as tabelas antigas, cria o esquema novo, copia linha por
linha, traduz os valores de enum (`no_ar`→`running`, `ligado`→`started`,
`operar`→`operate`) e o JSON da coluna `demo`, apaga as tabelas antigas e
grava `PRAGMA user_version = 1`.

Rodei no banco de produção, com backup antes. Contagens idênticas:

```
                 antes    depois
servidores        5   →   5   servers
sessoes          85   →  85   sessions
eventos         198   → 198   events
ajustes           1   →   1   settings
tokens            1   →   1   tokens
sessões abertas   3   →   3

tabelas depois: events, servers, sessions, settings, tokens   (nenhuma antiga sobrou)
user_version:   1
```

O JSON de demonstração também foi convertido:
`{"ativo":true,"estado":"no_ar",...}` → `{"active":true,"state":"running",...}`.

Tem teste para isso (`TestMigrationKeepsEverything`): ele monta um banco com o
esquema antigo, abre com o novo e confere linha por linha — inclusive que o
texto em português dos detalhes de evento **não** foi traduzido junto, porque
aquilo é conteúdo, não enum. Foi esse teste que pegou a chave `senha_hash`,
que eu tinha esquecido de renomear para `password_hash`.

### O que os testes pegaram

Quatro regressões que só apareceram rodando, não compilando:

1. **O painel ficava em "carregando…" para sempre.** O Go passou a mandar
   `event: state` no SSE e o frontend ainda escutava `estado`.
2. **`?limit=` era ignorado**: o handler ainda lia `limite` da query string.
3. **Textos de interface contaminados** pela renomeação automática ("Novo
   server", "Trocar password", "signOut", "follow o fim"). Varri tudo e
   devolvi para o português.
4. **O script de screenshots** apontava para as rotas antigas (`/novo`,
   `/servidor/:id`).

### Depois da refatoração

- `make check` limpo: gofmt, `go vet`, `tsc` e todos os testes.
- Painel reconstruído, `healthy` na 8099, as 8 telas abrindo (24 screenshots
  refeitos em claro, escuro e celular).
- Minecraft de teste ligado e desligado pelo painel, com o RCON respondendo,
  o MOTD de "dormindo" no gateway, o login fora da whitelist recusado sem
  ligar nada, e o desligamento salvando o mundo direito (`All dimensions are
  saved`, exit 0).
- **Dados de demonstração removidos** do painel que está no ar, a pedido do
  Edu: sobrou só o `Minecraft de Teste`, zero sessão fictícia, zero jogador
  fictício. O comando continua existindo como ferramenta de desenvolvimento,
  com aviso no README para não rodar em produção.

### Uma decisão que é do Edu

O projeto agora abre mão da convenção de doc comment do Go (aquele
`// Foo faz ...` em cada símbolo exportado, que alimenta o `go doc`). Foi
consequência direta da regra "sem comentários", e deliberada — se ele quiser
os doc comments de volta nos símbolos exportados, é só dizer.

---

## 11. Acertos depois da revisão (23/11)

### Rota de API desconhecida devolvia a SPA

`GET /api/servidores` (a rota velha), `/api/xpto` e até um método errado numa
rota existente respondiam **200 text/html** com o `index.html`. Um erro de
digitação no frontend viraria HTML chegando onde se espera JSON.

Agora qualquer coisa sob `/api/` que não exista responde **404 em JSON**; o
resto do caminho continua caindo no index da SPA, e os assets continuam
servidos com cache longo. Tem teste (`internal/web/spa_test.go`).

```
GET  /api/servidores        -> 404 application/json   {"error":"rota de API inexistente: GET /api/servidores"}
GET  /api/xpto              -> 404 application/json
GET  /api  e  /api/         -> 404 application/json
DELETE/PUT/PATCH /api/servers -> 404 application/json
GET  /  /players  /settings -> 200 text/html   (SPA, como antes)
GET  /apiary                -> 200 text/html   (não é rota de API)
```

> Essa correção expôs um segundo bug que estava escondido: o *healthcheck* do
> `compose.yml` ainda apontava para `/api/eu`, a rota antiga. Ele passava só
> porque recebia o HTML da SPA com 200. Apontado para `/api/me`.

### Comentário longo de desenho saiu do código

O bloco de 20 linhas do `minecraft_wake.go` explicando por que não usamos o
lazymc virou [`docs/DECISOES.md`](DECISOES.md), com mais espaço do que tinha
no código. No lugar ficou uma linha apontando para lá. Era o único bloco com
mais de 5 linhas; o resto são *porquês* de uma ou duas linhas, que continuam
ao lado do código que explicam. Total no Go: de 77 para 63 linhas.

Doc comment de símbolo exportado continua fora, como combinado.

### O bug que travou o Edu: o formulário não enxergava o nome

**Causa:** a renomeação para inglês passou por fora das chaves em string. O
template passou a declarar o campo como `name`, mas a tela ainda lia
`values["nome"]` — que nunca existe. Resultado: o id derivado saía vazio, o
bloco "como vai ficar" dizia *preencha o nome* e o botão **Criar servidor**
ficava desabilitado para sempre. Não era porta ocupada; o Edu interpretou
assim porque aconteceu logo depois de remover um servidor.

**Correção:** a tela não adivinha mais o nome da chave. Ela lê o campo pelo
**atributo que o template declara** (`attribute = "name"`, `"game_port"`),
então um template que chame a chave de outro jeito continua funcionando.

Varri todos os formulários atrás do mesmo erro: whitelist, configurações do
servidor, troca de senha, login e tokens estão todos ligados certo (`value` +
`onChange` em todos os controles, nenhum `defaultValue`). O único quebrado era
o do nome.

**Prova:** `make test-ui` dirige o painel num Chromium headless e faz o ciclo
inteiro pela tela — escolher o template, digitar, ver o botão habilitar,
criar, remover e criar outro na mesma porta:

```
[1] criar um servidor pela tela
  ok   escolheu o template do Minecraft
  ok   preencheu "nome do servidor" com "Teste UI Um"
  ok   o bloco "como vai ficar" enxergou o nome digitado
  ok   o botão Criar servidor ficou habilitado
  ok   foi para a tela do servidor (/server/teste-ui-um)
[2] remover pela tela
  ok   a tela avisa onde a pasta de dados vai ficar
  ok   o servidor saiu da lista
[3] criar outro na MESMA porta, logo depois
  ok   o segundo servidor foi criado
  ok   ficou na porta 25570
TUDO OK
```

### Porta ocupada agora diz de quem é

A recusa legítima passou a nomear o servidor, não só a porta:

> a porta 25566 já é do servidor "Servidor da Galera" (id servidor-da-galera)
> — escolha outra porta, ou mude a porta daquele servidor primeiro

### Pasta de dados que já existe

Antes o painel criava por cima em silêncio. Agora, se a pasta existir **e
tiver conteúdo** (o caso de um mundo de servidor removido), a criação para e
diz:

> a pasta de dados /home/edu/hd/jogos/painel/servidores/mc-teste já existe e
> tem 12 item(ns) dentro — provavelmente é o mundo de um servidor que foi
> removido do painel. Para usar esse mundo, marque "reaproveitar a pasta";
> para começar do zero, escolha outro nome. O painel nunca apaga mundo
> sozinho.

A tela mostra isso com uma caixinha **"reaproveitar a pasta e o mundo que já
estão lá"**. Pasta vazia não atrapalha. E na remoção, a confirmação agora diz
o caminho exato que vai ficar.

### Pastas órfãs

Apaguei só as **vazias** que eu mesmo tinha deixado (`minecraft-de-teste`,
`teste-ui-um`, `teste-ui-dois`) e a pasta de teste antiga `teste/`. Os mundos
com conteúdo — `mc-teste` (119M) e o `singularcafe61` que o Edu criou — não
foram tocados.

### Uma inconsistência que deixei de propósito

A pasta onde os mundos moram ainda se chama `servidores/`, em português. É
valor em string, não identificador, e renomear para `servers/` agora exigiria
mover 119M + 105M de mundo e reescrever o `data_dir` de cada servidor no
banco — com o Edu jogando. Fica para uma janela em que o painel possa parar.

### Testes novos

| teste | o que prova |
|---|---|
| `internal/web/spa_test.go` | rota de API inexistente devolve 404 JSON; o resto ainda cai na SPA |
| `internal/store/servers_test.go` → `TestCreateRemoveCreateSamePort` | remover libera a porta e o id na hora |
| `internal/manager/create_test.go` | o mesmo ciclo pelo caminho real, mais o conflito de porta nomeado e o consentimento para reaproveitar mundo |
| `tools/uitest/` (`make test-ui`) | o ciclo inteiro pela interface, num navegador de verdade |

---

## 12. Fase 2: mods, pack do cliente e MCP (23/11)

Servidor de teste próprio: **`lab-de-mods`**, FABRIC 1.21.4, porta 25569.
O `SingularCafe61` não foi tocado em nenhum momento.

### Mods pela tela

Aba **Mods** no detalhe do servidor, que só liga quando o loader aceita mod.
Busca no Modrinth filtrada por loader e versão, com o lado de cada mod à
vista. Aplicar escreve o ambiente e **recria o container**.

```
$ POST /api/servers/lab-de-mods/mods  (quatro vezes, pela tela)
  fabric-api   optional/optional
  lithium      optional/optional
  sodium       required/unsupported   <- só cliente
  ledger       unsupported/required   <- só servidor

$ POST /api/servers/lab-de-mods/mods/apply
MODRINTH_PROJECTS=fabric-api,ledger,lithium,sodium
MODRINTH_DOWNLOAD_DEPENDENCIES=required
msg="container recriado" server=lab-de-mods reason="aplicando 4 mod(s)"
```

Os `.jar` dentro do container depois de aplicar:

```
$ docker exec painel-lab-de-mods ls -la /data/mods/
-rw-rw-r-- 1 minecraft minecraft  2149128 fabric-api-0.119.4+1.21.4.jar
-rw-rw-r-- 1 minecraft minecraft  8142878 fabric-language-kotlin-1.14.2+kotlin.2.4.21.jar
-rw-rw-r-- 1 minecraft minecraft 18027239 ledger-1.3.7-fix.jar
-rw-rw-r-- 1 minecraft minecraft   797555 lithium-fabric-0.15.3+mc1.21.4.jar
-rw-rw-r-- 1 minecraft minecraft  1306799 sodium-fabric-0.6.13+mc1.21.4.jar
```

O `fabric-language-kotlin` entrou sozinho: é dependência do Ledger, e o
`MODRINTH_DOWNLOAD_DEPENDENCIES=required` trouxe junto.

E o servidor subindo com eles:

```
[mc-image-helper] Including required dependency 'Fabric Language Kotlin ...' of project 'Ledger'
[00:29:42] [main/INFO]: Loading 75 mods:
	- fabric-api 0.119.4+1.21.4
	- fabricloader 0.20.1
	- ledger 1.3.7-fix
	- lithium 0.15.3+mc1.21.4
[00:29:54] [main/INFO]: Initializing Ledger 1.3.7-fix
[00:30:16] [Server thread/INFO]: Done (14.378s)! For help, type "help"
```

### CurseForge

O Edu pediu no meio do caminho. Entrou como **segunda fonte, com a chave de
cada instalação**: campo em Configurações, chave guardada no banco, passada
ao container como `CF_API_KEY` junto com `CURSEFORGE_FILES`, e nunca devolvida
para a tela. Sem chave, a busca no CurseForge responde o que tem que
responder:

```
GET /api/curseforge                                   {"configured":false}
GET .../mods/search?q=jei&source=curseforge
  {"error":"o CurseForge precisa de uma chave de API: ponha a sua em Configurações"}
```

### O pack do cliente

```
$ curl .../api/servers/lab-de-mods/mrpack -o lab.mrpack
Content-Type: application/x-modrinth-modpack+zip
Content-Disposition: attachment; filename="lab-de-mods-1.21.4.mrpack"
X-Pack-Included: fabric-api,lithium,sodium

conteúdo do zip: modrinth.index.json, overrides/
dependencies: {"fabric-loader": "0.20.1", "minecraft": "1.21.4"}
arquivos: 3
  mods/fabric-api-0.119.4+1.21.4.jar   env={client:optional, server:optional}
  mods/lithium-fabric-0.15.3+mc1.21.4.jar  env={client:optional, server:optional}
  mods/sodium-fabric-0.6.13+mc1.21.4.jar   env={client:required, server:unsupported}
  (cada um com sha1, sha512, fileSize e a URL do cdn.modrinth.com)
```

**`ledger` ficou de fora**, que é o ponto: é `client_side: unsupported`, e um
mod de servidor dentro do pack quebra a importação de quem instala.

O botão **Link para a galera** cria um token de escopo `pack` — serve só para
baixar aquele pack, é revogável, e é a única rota que aceita o token na URL,
porque um link de download aberto no navegador não manda cabeçalho.

### Servidor MCP

```
$ POST /mcp  sem Authorization                        -> 401
$ POST /mcp  initialize
{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},
 "serverInfo":{"name":"painel-jogos","version":"fase1"}}

$ POST /mcp  tools/list   -> 13 ferramentas, cada uma dizendo o escopo
```

A trava de caminho, testada contra o painel no ar:

```
../../etc/passwd        -> só dá para mexer em config/ e datapacks/ — "etc" está fora
world/level.dat         -> "world" está fora
server.properties       -> "server.properties" está fora
datapacks/../../etc/x   -> "etc" está fora
```

Escrevendo um datapack pelo MCP e provando que o jogo enxergou:

```
$ write_file datapacks/historia/pack.mcmeta                      gravado (103 bytes)
$ write_file datapacks/historia/data/historia/function/inicio.mcfunction  gravado (27 bytes)

caiu em:  <dados>/world/datapacks/historia/pack.mcmeta
          <dados>/world/datapacks/historia/data/historia/function/inicio.mcfunction

$ rcon reload          -> Reloading!
$ rcon datapack list   -> There are 6 data pack(s) enabled: [vanilla (built-in)],
                          [fabric (Fabric mod)], ..., [file/historia (world)]
$ rcon function historia:inicio -> Running function historia:inicio
```

`datapacks/` é mapeado para dentro do mundo porque é onde o Minecraft procura,
sem que o resto do mundo fique ao alcance.

### Registrar no Claude Code

```sh
claude mcp add --transport http painel-jogos \
  http://100.64.242.108:8099/mcp \
  --header "Authorization: Bearer pj_SEU_TOKEN"
```

### Estado no fim

```
painel: running healthy          LAN 200   Tailscale 200
make test:    10 pacotes ok
make test-ui: TUDO OK (criar -> remover -> criar na mesma porta)

SingularCafe61: NEOFORGE 1.21.1, porta 25565, mundo 14M, 4 sessões no histórico
lab-de-mods:    parado (exit 0), fica cadastrado para o Edu olhar a aba
```

### Uma coisa que o Edu fez no meio e vale registrar

Às 03:30 ele removeu e recriou o `SingularCafe61` duas vezes pela tela,
trocando de VANILLA para **NEOFORGE 1.21.1**. O mundo sobreviveu às duas
vezes — é a proteção de pasta de dados funcionando, e o `level.dat` confirma
1.21.1, casando com o loader novo. Nenhuma sessão do histórico se perdeu.

---

## 13. Quatro bugs do fluxo de mods (23/11)

Todos achados montando um modpack de verdade. Comecei **reproduzindo** a falha
num servidor de teste meu (`lab-neoforge`, NeoForge 1.21.1, porta 25568) para
capturar a mensagem exata antes de escrever qualquer linha.

### 1. Falha de download matava o servidor em silêncio

Reproduzido na primeira tentativa:

```
$ docker inspect painel-lab-neoforge --format '{{.State.ExitCode}}'   ->  1
$ GET /api/servers/lab-neoforge
  state=stopped  error=''        <- o bug: nada
```

O log do container, por extenso:

```
[mc-image-helper] ERROR : 'modrinth' command failed. Version is 1.78.3
NoApplicableVersionsException(project=Project(slug=null, id=7tEfOcA7, ...),
 versions=[Version(..., name=MezzConfig 0.7.1 for NeoForge 1.21.1, versionType=beta),
           ... 18 versões, todas beta ...],
 versionType=VersionTypePref(versionType=release, prefersBest=false))
   at me.itzg.helpers.modrinth.ModrinthCommand.processProjects(ModrinthCommand.java:201)
   ... 22 linhas de stack trace ...
```

Depois da correção, o mesmo servidor:

```
$ GET /api/servers/lab-neoforge
state=stopped
error=o mod "MezzConfig" só tem versão beta para NeoForge 1.21.1, e este servidor
      está aceitando só release — por isso o download parou e nenhum mod foi instalado
```

Na tela isso é uma faixa vermelha no topo da aba Mods, com o toggle
**"Aceitar versões beta de mod"** logo abaixo — a saída, que antes só existia
editando variável de ambiente na mão. E o histórico ganhou a linha:

```
04:37:18  mods_failed  o mod "MezzConfig" só tem versão beta para NeoForge 1.21.1 — ligue "aceitar versões beta"
```

A detecção não é só do aplicar: qualquer container que saia sozinho com
código diferente de zero vira evento `crashed`. A mensagem fica num campo
próprio (`crash`), porque o `errMsg` é limpo a cada passo do laço de estado —
era por isso que ela sumiria cinco segundos depois.

### 2. Aplicar deixava o servidor parado

A causa estava na dança de locks: o recriar devolvia o religamento para o
`StartServer` soltando e repegando o mutex no meio. Perdida a corrida, o
`StartServer` respondia "já tem uma operação em andamento" e ninguém via —
container parado em `Created`.

Agora o aplicar é uma operação só, do começo ao fim, segurando o lock. Prova,
com o servidor no ar:

```
04:34:07  apply_mods
04:36:46  {"restarted": true, "running": true,
           "message": "2 mod(s) aplicados e o servidor voltou ao ar"}
```

Dois minutos e trinta e nove segundos — a chamada só voltou quando o RCON
respondeu. E com o servidor dormindo:

```
{"left_stopped": true,
 "message": "mods gravados. O servidor estava dormindo e continua dormindo:
             os mods são baixados na primeira vez que ele ligar."}
```

### 3. Sobra de aplicação que falhou

A pasta do `lab-neoforge` depois da falha tinha exatamente o que o Edu
descreveu:

```
-rw-rw-r-- 2375741 jei-1.21.1-neoforge-19.64.0.455.jar     <- 2,3 MB, truncado
```

Aplicando de novo com beta ligado, sem limpar nada na mão:

```
-rw-rw-r-- 7103771 jei-1.21.1-neoforge-19.76.1.478.jar     <- 7,1 MB, inteiro
-rw-rw-r--  347249 mezz_config-1.21.1-neoforge-0.7.1-standalone.jar
JEI duplicado? 1 ocorrência
```

O que faz isso é `REMOVE_OLD_MODS=TRUE` + `REMOVE_OLD_MODS_INCLUDE=*.jar`,
que é o mecanismo da própria imagem: limpa antes de instalar. Aplicar virou
idempotente. O preço, consciente: `.jar` posto na mão em `mods/` some na
próxima aplicação.

### 4. O MCP não aplicava

Entrou `apply_mods` (escopo admin), que faz o fluxo inteiro e devolve o
resultado — inclusive o erro:

```
$ apply_mods {"server":"lab-neoforge","allow_beta":false}
{
  "mods": ["jei", "modernfix"],
  "restarted": true, "running": false, "failed": true, "exit_code": 1,
  "failure": {
    "summary": "o mod \"MezzConfig\" só tem versão beta para NeoForge 1.21.1, ...",
    "hint": "ligue \"aceitar versões beta\" nesta aba e aplique de novo"
  }
}
```

19 segundos, com a causa — em vez de oito minutos de silêncio. Montar modpack
pelo chat agora vai do começo ao fim sem `curl`.

### Testes novos

| teste | o que prova |
|---|---|
| `TestExplainBetaOnlyDependency` | a tradução, contra o log real que eu capturei |
| `TestExplainFallsBackToTheErrorLine` | erro desconhecido vira a linha de ERROR, sem stack trace |
| `TestCrashIsReportedNotSwallowed` | container que morre vira erro na tela e evento, e a mensagem sobrevive ao refresh |
| `TestModEnvCleansOldJars` | `REMOVE_OLD_MODS` ligado com mods, e tudo limpo quando a lista esvazia |
| `TestSetAllowBetaTogglesTheEnv` | o toggle de beta vai e volta |

### Estado no fim

```
painel: running healthy     LAN 200   Tailscale 200
make test: 10 pacotes ok    make test-ui: TUDO OK

SingularCafe61: container 6dc5d5f4c667, running, restarts=0
                12 jars (Create 6.0.10, JEI 19.76.1.478), mundo 14M, 5 sessões
                não foi tocado em nenhum momento
```
