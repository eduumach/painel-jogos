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

## 7. Aplicar mods é uma operação que vai até o fim, e conta se morreu

**Onde no código:** `internal/manager/mods.go`, `internal/manager/modfailure.go`

A primeira versão escrevia a lista no container, recriava e dava o assunto
por encerrado. Na prática isso produziu o pior resultado possível: o
download de uma dependência falhou, o container saiu com código 1, e o painel
seguiu mostrando "dormindo". O Edu só descobriu entrando no jogo e não
achando os mods.

Agora aplicar faz o ciclo inteiro:

1. grava o ambiente (incluindo `REMOVE_OLD_MODS`, ver abaixo);
2. recria o container;
3. **se o servidor estava no ar, religa** — e espera o RCON responder antes de
   dizer que acabou. Se estava dormindo, continua dormindo, mas a tela avisa
   que os mods só serão baixados quando ele ligar;
4. se o container morrer, lê o log, **traduz** o erro e mostra em vermelho na
   aba Mods, além de gravar no histórico.

A tradução vive em `ExplainFailure`. Ela existe porque o que o itzg imprime é
um `NoApplicableVersionsException` de duzentos caracteres seguido de stack
trace — informação zero para quem só quer jogar. O caso que motivou isso
vira: *o mod "MezzConfig" só tem versão beta para NeoForge 1.21.1, e este
servidor está aceitando só release*. Com a saída junto: ligar "aceitar
versões beta".

A morte silenciosa também é detectada fora do aplicar: qualquer container que
saia sozinho com código diferente de zero vira um evento `crashed` e uma
mensagem que **sobrevive ao laço de atualização** — por isso existe o campo
`crash`, separado do `errMsg`, que é limpo a cada passo.

## 8. A pasta de mods é refeita a cada aplicação

**Onde no código:** `internal/manager/mods.go`, em `modEnv`

Um download que falha no meio deixa `.jar` pela metade. Na primeira vez isso
rendeu **dois JEI** na mesma pasta — um truncado de 2,3 MB e um inteiro de
7,1 MB. Dois jars do mesmo mod é crash na certa no dia em que o loader
resolver ler os dois.

A aplicação passa `REMOVE_OLD_MODS=TRUE` com `REMOVE_OLD_MODS_INCLUDE=*.jar`,
que é o mecanismo da própria imagem: ela limpa antes de instalar. O efeito é
que aplicar é idempotente — a pasta termina exatamente com a lista atual,
independente do que tenha sobrado da tentativa anterior.

O preço, que é consciente: um `.jar` posto na mão dentro de `mods/` some na
próxima aplicação. Quem manda na lista é o painel.

## 9. Contraste: os rótulos eram bonitos e ilegíveis

**Onde no código:** `web/src/index.css`

A cor terciária (`--c-tenue`) pintava todo rótulo em caixa alta, toda ajuda de
campo, toda data e todo estado vazio — e tinha **2,79:1** no tema claro e
**3,66:1** no escuro, contra os 4,5:1 que a WCAG pede para texto pequeno. O
verde do "no ar" e o âmbar do "subindo" tinham 3,38:1 no claro: justamente as
palavras que dizem se dá para jogar agora.

A correção escurece a cor terciária **e** a secundária, para não perder os três
degraus de hierarquia:

| token | antes (claro) | depois (claro) | antes (escuro) | depois (escuro) |
|---|---|---|---|---|
| `fraco` | 5,35 | 6,72 | 6,96 | 6,96 |
| `tenue` | 2,79 ❌ | 4,98 ✅ | 3,66 ❌ | 5,40 ✅ |
| `noar` | 3,38 ❌ | 5,06 ✅ | 9,39 | 9,39 |
| `espera` | 3,38 ❌ | 5,63 ✅ | 8,38 | 8,38 |
| `borda` | 1,24 | 1,24 | 1,24 (card sumia) | 1,48 |

O preço: o cinza dos rótulos ficou menos delicado. Legibilidade ganha de
delicadeza numa ferramenta de uso diário.

## 10. Ligar mostra as fases de verdade, lidas do log, em vez de um spinner

**Onde no código:** `internal/manager/phase.go`, `web/src/components/Phases.tsx`

Ligar um Minecraft leva de 30 s a 3 min, e o painel sabia disso só como
"subindo". O container escreve o que está fazendo: `[init]`, as linhas de
download do mc-image-helper, `Preparing level`, `Preparing spawn area: 45%` e
o `Done (31.456s)!`. O observador de log, que já existia para contar quem
entrou e saiu, passou a ler também a fase e a guardar o instante de cada uma.

A tela mostra a lista do que já aconteceu com o tempo de cada etapa, a barra
de porcentagem do mundo quando ela existe, e o que vem a seguir. Nenhum número
é inventado: se o log não disser, a tela não diz.

Duas armadilhas resolvidas: o itzg volta a escrever linhas de `[init]` depois
dos downloads (a fase só anda para a frente) e o log continua vindo com o
servidor no ar (só conta fase enquanto o estado é `starting`).

## 11. A RAM da máquina vem do Docker, não de `/proc/meminfo`

**Onde no código:** `internal/dockersvc/dockersvc.go`, `internal/web/web.go`

`/proc/meminfo` não existe no Windows — o painel mostrava zero lá. O daemon do
Docker responde `MemTotal` e `NCPU` em qualquer sistema (`client.Info`), e no
Windows com WSL2 devolve a memória da VM, que é o teto real de um servidor de
jogo naquela máquina. A RAM total do Windows seria um número bonito e mentiroso.

Com isso o indicador mudou de sentido: não é mais "RAM da máquina" com o uso do
sistema inteiro, é **"RAM dos servidores"**, e o uso é a soma do que os
containers de jogo estão consumindo — que o painel já media por container. Se o
Docker não responder, a tela esconde o indicador em vez de mostrar zero.

O mesmo número alimenta a dica do campo de RAM na criação do servidor, que
antes dizia uma frase escrita para a máquina de uma pessoa só.

## 12. O avatar do jogador é buscado pelo painel, nunca pelo navegador

**Onde no código:** `internal/web/avatar.go`, `web/src/components/Avatar.tsx`

A cabeça do skin é o pixel art que o produto já tem de graça, e ela identifica
um jogador mais rápido que qualquer ícone. Mas apontar o `<img>` direto para um
serviço de fora entregaria a cada render os nicks e o IP de quem abriu a tela.

Então o painel busca no servidor, guarda em disco (`<dados>/avatares/`, validade
de 7 dias) e serve dali. O UUID sai primeiro do `usercache.json` que o próprio
servidor de jogo escreveu — mais confiável que perguntar por nome — e só quando
não tem é que se pergunta à Mojang; a resposta negativa também fica em cache,
para não repetir a pergunta a cada tela.

Quando não há skin (nick inventado, serviço fora, sem internet), o painel
desenha um avatar determinístico: cor do matiz derivada do hash do nick mais as
iniciais. Nunca aparece caixa quebrada. O nick continua escrito ao lado: o
avatar soma, não substitui.

Fontes: Crafatar por UUID, Minotar por nome, as duas em constantes no alto do
arquivo para trocar fácil.

## 13. Dois jeitos de ícone, e a recomendação é o traço

**Onde no código:** `web/src/icons.tsx`, `web/src/icons-pixel.ts`, `web/src/variant.ts`

O pedido foi testar pixelarticons (MIT) no lugar do lucide. Os dois estão no
painel, escolhidos em **Ajustes → aparência**, e os traçados dos 23 ícones
usados foram copiados para um arquivo só, com o aviso de licença, para não
carregar um pacote de 1036 ícones por causa de 23.

A recomendação é **manter o traço (lucide) e deixar o pixel só no avatar**, por
um motivo medido, não por gosto: o pixelarticons é desenhado numa grade de 24
unidades. Em 24 px cada unidade cai num pixel inteiro e o desenho sai nítido;
em 12 px cai em meio pixel, que só fecha em tela de densidade 2×; em 16 ou 18 px
— os tamanhos que a interface usa — a unidade cai em 0,67 ou 0,75 de pixel e o
ícone sai borrado em qualquer tela. Ou se desenha a interface inteira em torno
de 24 px, engordando tudo, ou se aceita ícone borrado ao lado de texto nítido.

A referência que o Edu mandou concorda: nas quatro imagens, o pixel está no
avatar, no mascote e na textura de fundo — **os ícones de interface são de
traço**. É o avatar que dá o sotaque de Minecraft, e ele já está lá.

A escolha continua sendo dele: é uma chave em Ajustes, não uma decisão trancada.

## 14. No celular, barra de abas em vez de gaveta

**Onde no código:** `web/src/components/Layout.tsx`

A gaveta lateral tinha dois problemas: ela ficava no DOM fora da tela e
continuava recebendo o Tab (o teclado entrava num menu invisível), e toda
navegação custava dois toques, o primeiro deles no canto mais longe do polegar.

Virou uma barra de abas flutuante, com alvo de 48 px, dentro do alcance do
polegar e com a área segura do aparelho respeitada. A gaveta deixou de existir
— o que também fez o problema de foco sumir, em vez de ser remendado com
`inert`. Na tela do servidor, a ação principal ganhou uma barra própria logo
acima das abas: no celular, "Ligar" não fica no topo da página.

## 15. Uma linha do tempo, não três lugares

**Onde no código:** `web/src/components/Timeline.tsx`

Log do container, histórico de sessões e eventos eram três listas diferentes,
em três lugares, com três formatos. Quem abre o painel quer saber o que
aconteceu com o servidor — não em qual das três listas isso foi registrado.

Agora é uma linha do tempo só, em português corrido ("21:08 ligou · 21:09 Edu
entrou · 22:14 desligou"), com a carinha de quem entrou e saiu, agrupada por
dia. O log cru continua disponível, recolhido, no fim da página: quem precisa
dele sabe o que está procurando.

O mesmo componente desenha a tela de Atividade, que é a mesma coisa sem filtro
de servidor.

## 16. A porta do painel na internet: freio no login e uma tranca de verdade

**Onde no código:** `internal/web/guard.go`, `internal/web/web.go`

A 8099 foi encaminhada no roteador para um amigo configurar mods, e o log
mostrou login vindo do IP público da casa. O que existia contra tentativa em
série era um `time.Sleep(time.Second)` na resposta errada — que não segura
nada: dez requisições em paralelo dormem juntas e respondem juntas.

### O freio

Contagem por endereço, em memória:

| erros | o que acontece |
|---|---|
| 1 a 3 | resposta na hora |
| 4 | a resposta demora 1 s |
| 5 | **bloqueio de 1 minuto** (`429` com `Retry-After`), e o bloqueio vira linha na Atividade |
| rodada seguinte | as tentativas voltam, e o próximo bloqueio é o dobro, até o teto de 15 min |
| acertou | a contagem some inteira |

Duas escolhas que valem explicar. **Bloquear não conta como tentativa**: quem
está de castigo e insiste não aumenta o castigo, senão quem esqueceu a senha
ficaria preso num poço que só fundo. E **o castigo cresce por rodada
cumprida**, não por erro: dá cinco tentativas novas a cada volta, o que é
suficiente para uma pessoa e inútil para um robô, que precisaria de milhões.

A memória é do processo: reiniciar o painel limpa os bloqueios. É aceitável —
a conta existe para tornar a força bruta inviável no tempo, e quem reinicia o
painel é quem tem a máquina.

### A tranca

O modo **só rede local** (desligado por padrão) recusa com `403`, antes de
qualquer rota, tudo que não vier de `127/8`, `10/8`, `172.16/12`,
`192.168/16`, `100.64/10` (Tailscale) ou IPv6 local. É a tranca que sobrevive
a esquecer a porta aberta no roteador: mesmo com a porta encaminhada, de fora
não se chega nem na tela de senha.

O painel **não deixa ligar a tranca de fora da rede local** — ligar de fora
trancaria quem está ligando do lado de fora.

E quando o acesso vem de fora sem a tranca ligada, a tela avisa: "este painel
está sendo acessado pela internet", com link para o ajuste. Informação, não
bloqueio: quem encaminhou a porta de propósito continua trabalhando.

### O resto da superfície

Cookie de sessão `HttpOnly`, `SameSite=Lax` e `Secure` **só quando a conexão é
https** — marcar `Secure` num painel servido por http faria o navegador
descartar o cookie e ninguém entraria. O `X-Forwarded-Proto` de um proxy só
vale se o proxy estiver na própria máquina. Resposta de API com
`Cache-Control: no-store`, e todas com `nosniff`, `Referrer-Policy:
no-referrer` e `X-Frame-Options: DENY`.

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
| campo com menos de 16 px faz o Safari do iPhone dar zoom e não voltar | `web/src/index.css` |
| a animação de entrada do card usa `@starting-style`, senão ela repetiria a cada estado do SSE | `web/src/index.css` |
| o tipo de evento é gravado em inglês; a migração 2 traduz o que ficou para trás | `internal/store/migrate.go` |

Para o que é operação — como subir, como atualizar, onde fica cada coisa — o
lugar é o [README](../README.md).
