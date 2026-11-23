# Auditoria da interface — antes do refino

Feita com a skill `impeccable` (fluxo `audit`), mais `emil-design-eng`, `mobile-native`,
`break-ui`, `animate`/`choreograph`/`remove-animations` e o que serve da `taste-skill`.

**Como foi medido.** Contraste calculado com a fórmula do WCAG 2.1 sobre os tokens do
`index.css` (não é estimativa de olho: é a razão de luminância de cada par cor/fundo, nos
dois temas). O detector mecânico da `impeccable` rodou sobre os 13 arquivos da interface.
O resto é leitura de código e render em Chromium de container a 1440, 768 e 390 px, claro e
escuro — a máquina não tem Chrome, então a checagem em navegador real da `taste-skill` foi
feita com o `tools/screenshots` e o `tools/uitest` do próprio projeto.

## Nota por dimensão

| # | Dimensão | Nota | Achado principal |
|---|---|---|---|
| 1 | Acessibilidade | 2/4 | `--c-tenue`, a cor de **todos** os rótulos, falha AA nos dois temas (2,79:1 claro / 3,66:1 escuro) |
| 2 | Desempenho | 3/4 | relógio global de 1 s redesenha a árvore inteira; `left` e `width` animados |
| 3 | Tema | 3/4 | sistema de tokens inteiro e coerente, mas a borda no escuro tem 1,24:1 e o card some do fundo |
| 4 | Responsivo | 2/4 | campo de 13,5 px faz o iPhone dar zoom; gaveta fora da tela continua focável; sem `viewport-fit`/`theme-color` |
| 5 | Integridade | 3/4 | detector limpo e um só sistema de componentes, mas 6 textos vazados do rename e 11 tamanhos de fonte sem escala |
| **Total** | | **13/20** | Aceitável — precisa de trabalho, não de redesenho |

## Veredito de integridade

**Passa.** A interface é um sistema próprio e coerente: um conjunto de tokens, um
`base.tsx` com os componentes, dois temas de verdade, nenhuma cor solta fora dos tokens
(exceto um véu `bg-black/20`) e nenhuma dependência pesada. O detector mecânico da
`impeccable` não achou nada (`[]`). O que existe é dívida de acabamento, não deriva de
sistema — por isso o trabalho é refinar, e não redesenhar.

## Contraste medido (razão WCAG, texto pequeno exige 4,5)

| Cor | Sobre | Claro | Escuro |
|---|---|---|---|
| `tinta` (texto) | superfície | 19,18 ✅ | 16,71 ✅ |
| `fraco` (secundário) | superfície | 5,35 ✅ | 6,96 ✅ |
| **`tenue`** (rótulos, ajuda, datas, vazios) | superfície | **2,79 ❌** | **3,66 ❌** |
| **`noar`** ("no ar", 13–15 px) | superfície | **3,38 ❌** | 9,39 ✅ |
| **`espera`** ("subindo", avisos) | superfície | **3,38 ❌** | 8,38 ✅ |
| `alerta` (erro) | superfície | 5,44 ✅ | 6,77 ✅ |
| `borda` | superfície | 1,24 | **1,24** (card some) |

O pedido original falava em "contraste no escuro". A medição mostra o contrário: **o tema
claro é o pior dos dois** — é nele que o verde, o âmbar e a cor dos rótulos falham. No
escuro o problema não é texto, é a borda.

## Achados por severidade

### P1 — corrigir antes de usar

1. **`tenue` falha AA nos dois temas** · `index.css` · acessibilidade · WCAG 1.4.3.
   É a cor de todo rótulo em caixa alta, toda ajuda de campo, toda data e todo estado
   vazio. *Correção: escurecer para 4,98:1 no claro e clarear para 5,40:1 no escuro,
   escurecendo junto o `fraco` para manter os três degraus de hierarquia.*
2. **`noar` e `espera` falham no claro** · `base.tsx` · acessibilidade · WCAG 1.4.3.
   São exatamente as palavras que dizem se dá para jogar agora. *Correção: verde
   `#0f7f49` (5,06) e âmbar `#96590a` (5,63).*
3. **Borda invisível no escuro** · `index.css` · tema. Card `#121212` sobre fundo
   `#0a0a0a` com borda de 1,24:1: a separação some. *Correção: borda `#323230`.*
4. **Campo de texto com 13,5 px** · `base.tsx` · responsivo · `mobile-native` §4.
   Abaixo de 16 px o Safari do iPhone dá zoom ao focar e **não volta**. *Correção:
   16 px em `(pointer: coarse)`, sem desligar o zoom do usuário.*
5. **Gaveta fora da tela continua focável** · `Layout.tsx` · acessibilidade · WCAG 2.4.3.
   No celular o menu ficava no DOM com `-translate-x-full`: o Tab entrava num menu
   invisível. *Correção: a gaveta deixou de existir (barra de abas flutuante).*
6. **Nenhum respeito a `prefers-reduced-motion`** · `index.css` · acessibilidade ·
   WCAG 2.3.3. E o pulso infinito roda para sempre num elemento permanente.
   *Correção: alternativa mais lenta e sem movimento, em vez de matar tudo com `0.01ms`.*
7. **Sem `viewport-fit=cover` e sem `theme-color`** · `index.html` · `mobile-native` §7 e §10.
   A barra do navegador no celular fica branca no tema escuro e o conteúdo não respeita
   o notch.
8. **Estado vazio como quatro travessões** · `ServerCard.tsx`. Um servidor dormindo
   mostrava `—`, `—`, `—`, `—` — e a informação existe: RAM reservada, minutos até
   desligar, quantos estão na lista, e o que vai acontecer quando alguém entrar.
9. **"carregando…" como tela de carregamento** · 5 telas. Texto solto no lugar do
   conteúdo, com o layout pulando quando chega.

### P2 — corrigir nesta passada

10. **11 tamanhos de fonte ad-hoc** (10,5 / 11 / 11,5 / 12 / 12,5 / 13 / 13,5 / 14 / 15 / 19 / 22 px),
    sem escala e com degraus de 0,5 px — `taste-skill` e `emil`: não há hierarquia, há sorte.
11. **Animação em propriedade de layout** · `base.tsx`: `transition-[left]` no interruptor e
    `width` na barra. *`emil`: só `transform` e `opacity`.*
12. **Abas sem semântica** · `ServerDetail.tsx`: `role="tablist"`, `aria-selected` e navegação
    por seta ausentes.
13. **Alvos de toque de 24–30 px** no menu e no fechar · WCAG 2.5.8 pede 24, o confortável é 44.
14. **Texto truncado sem como ler o valor** · pasta de dados e variáveis do jogo, sem `title`.
15. **40 jogadores viram um parágrafo** · `ServerCard.tsx` fazia `players.join(", ")`.
16. **Log sem `break-words`** · linha de 800 caracteres sem espaço estoura a caixa.
17. **Superfícies do navegador sem tema** · `::selection` e cursor de texto com o padrão do
    navegador (`impeccable`, craft floor: é o sinal mais barato de que a página foi feita).
18. **Medida de linha de 100+ caracteres** nos parágrafos de explicação dos cards.
19. **Números sem `tabular-nums`** em parte das telas: a coluna dança a cada segundo.
20. **`Player` / `Sessions` / `Seconds`** em CamelCase na API, fora do padrão snake_case do
    resto (`/api/players`).
21. **Tipo TS morto**: `pasta_dados_mantida` — o Go responde `data_dir_kept`.
22. **Nomes quebrados pelo rename**: `const [setSaving2, setSaving]` (2×), `AppState as Bolinha`,
    `setTexto`, `setEu`, `mudanca`, `corpo`.
23. **Seis textos vazados do rename**, visíveis na tela: "mais N **events** no histórico",
    "repita a **password**", "**players** por", "baixando **image**", "Criar **server**",
    "**Server** "x" não está cadastrado".
24. **Relógio global de 1 s** · `state.ts`: `setTick` na raiz redesenha toda a árvore a cada
    segundo. Aceitável nesta escala, mas é a primeira coisa a mudar se a lista crescer.

### P3 — se sobrar tempo

25. Sem link "ir para o conteúdo".
26. Bolinha de conexão só com `title`, sem nome acessível.
27. Botão carregando sem `aria-busy`.

## Padrões, não acidentes

- **A cor terciária é usada demais.** `tenue` aparece em rótulo, ajuda, data, vazio, badge e
  placeholder. Uma cor que falha AA em seis papéis diferentes é um problema de sistema, não
  de tela.
- **O tamanho de fonte era escolhido por tela, não pelo sistema** — daí 11 valores.
- **O celular nunca foi tratado como alvo de toque**, só como largura: tudo encolhe e cabe,
  mas o alvo, o zoom do campo e o alcance do polegar não foram pensados.
- **Estado vazio = travessão.** Repetido em card, detalhe e listas.

## O que já estava bom (e foi mantido)

- Um conjunto de tokens para dois temas, sem cor solta pelas telas.
- `base.tsx` como único lugar de botão, campo, card e rótulo.
- Foco visível global (`*:focus-visible`), rótulo em todo campo, `aria-checked` no interruptor.
- Tailwind v4 já embrulha todo `hover:` em `@media (hover: hover)` — o *hover grudado* do
  celular, que a `mobile-native` lista primeiro, nunca existiu aqui.
- Detector mecânico da `impeccable`: nenhum achado.
- Barra de rolagem já tematizada; `color-scheme` declarado.
- Nenhuma biblioteca de UI pesada: React + Tailwind + lucide, e mais nada.

## Ordem recomendada

1. **P1 de contraste e tema** (tokens) — resolve 3 achados num arquivo.
2. **P1 de celular** (`mobile-native`): 16 px, `viewport-fit`, `theme-color`, alvo de toque.
3. **P1 de estado**: estados vazios com informação de verdade e esqueletos no lugar de
   "carregando…".
4. **P2 de tipografia**: escala com nome, aplicada em todas as telas.
5. **P2 de semântica e dados feios**: abas, `title`, `break-words`, pior caso.
6. **Movimento**, só depois do resto: estado do servidor, entrada do card, progresso real.

---

# O que mudou, e qual skill apontou

Screenshots: `docs/screenshots/ui-antes/` e `docs/screenshots/ui-depois/`
(1440, 768 e 390, claro e escuro), `docs/screenshots/ui-direcoes/` (os dois
jeitos de ícone lado a lado) e `docs/screenshots/ui-pior-caso/` (dados feios).

## Cor, contraste e tema

| mudança | skill | por quê |
|---|---|---|
| `tenue` 2,79 → 4,98 (claro) e 3,66 → 5,40 (escuro); `fraco` 5,35 → 6,72 | impeccable (audit) | era a cor de todo rótulo e falhava AA nos dois temas |
| `noar` e `espera` escurecidos no claro (3,38 → 5,06 / 5,63) | impeccable | "no ar" e "subindo" são as palavras que mais importam |
| borda do escuro 1,24 → 1,48 e sombra de card de verdade | impeccable + referência 02 do Edu | no escuro o card sumia no fundo |
| `::selection`, cursor de texto e barra de rolagem no tom do tema | impeccable (craft floor) | "as superfícies que você não desenhou também carregam o desenho" |
| tema automático / claro / escuro em Ajustes | pedido do Edu | antes só seguia o sistema |

## Tipografia e ritmo

| mudança | skill | por quê |
|---|---|---|
| 11 tamanhos ad-hoc → escala de 6 (`micro` 11, `meta` 12, `sm` 13, `base` 14, `lg` 15, `title` 22), cada um com entrelinha e tracking próprios | taste-skill + emil | degraus de 0,5 px não são hierarquia |
| título com tracking -0,02em | emil ("large headings look off → tighter tracking") | |
| parágrafo de explicação com medida máxima de 68 caracteres | impeccable (craft floor) | linha de 100+ caracteres cansa |
| `tabular-nums` em todo número que muda | emil ("numbers jitter") | a coluna dançava a cada segundo |
| plural de verdade ("1 pessoa jogando" / "40 pessoas jogando") | break-ui ("1 members") | |

## Estado, movimento e progresso

| mudança | skill | por quê |
|---|---|---|
| dormindo **respira** devagar, acordando pulsa, no ar dá um pulso único e para | choreograph + pedido do coordenador | o estado tem de ser legível sem ler texto |
| fases reais de ligar, com tempo de cada uma e % do mundo | pedido do coordenador; animate (propósito: indicar estado) | spinner de 2 minutos não informa nada |
| card entra com `@starting-style` (só na inserção) | emil (`@starting-style`) + choreograph (uma entrada por container) | a lista é redesenhada a cada evento do SSE; animação comum repetiria |
| barra de progresso ao aplicar mods, com a fase e o tempo | animate | a operação leva minutos |
| botão com `scale(0.98)` ao pressionar, curva `--ease-out` própria | emil ("buttons must feel responsive") | |
| `transition-[left]` e `width` trocados por `transform` | emil ("only animate transform and opacity") | propriedade de layout engasga |
| chevron do card não desliza mais no hover | remove-animations (porta: visto dezenas de vezes por dia → reduzir) | decoração em superfície de alta frequência |
| busca por teclado **sem** animação de abrir | emil ("never animate keyboard-initiated actions") | Raycast não anima, e é o certo |
| `prefers-reduced-motion` com alternativa suave, não com `0.01ms` global | impeccable (audit) + emil | reduzir movimento ≠ matar o feedback |

## Celular

| mudança | skill | por quê |
|---|---|---|
| campos com 16 px em ponteiro grosso | mobile-native §4 | abaixo disso o Safari do iPhone dá zoom e não volta |
| `viewport-fit=cover`, `theme-color` por esquema, `interactive-widget` | mobile-native §7 e §10 | barra do navegador destoava; conteúdo passava sob o notch |
| `-webkit-tap-highlight-color: transparent`, `touch-action: manipulation`, `user-select: none` nos controles | mobile-native §2, §5, §8 | flash cinza ao tocar, 300 ms de atraso, seleção do rótulo no toque longo |
| `overscroll-behavior` na raiz e `contain` nas listas internas | mobile-native §6 | o "puxar para atualizar" sequestrava a rolagem |
| gaveta lateral → **barra de abas flutuante** de 48 px | mobile-native + referência 04 | dois toques e o alvo no canto mais longe do polegar |
| ação principal numa barra própria acima das abas | pedido do coordenador | "Ligar" não pode ficar no topo da página num celular |
| área segura respeitada em cabeçalho, abas e conteúdo | mobile-native §7 | |

## Dados feios (break-ui)

Dataset de pior caso em `web/src/dev/` (só em desenvolvimento, por
`?data=worst|empty|one`): nome de 67 caracteres, 40 jogadores com nicks reais
de 16 caracteres, 30 mods, log de 800 caracteres por linha, caminho do Windows
de 130 caracteres, whitelist vazia, lista com 1 item e lista vazia.

| o que quebrou | correção |
|---|---|
| **a página inteira rolava para o lado** a 390 e 768: um item de grade com conteúdo largo esticava todos os cards | `grid-cols-[minmax(0,1fr)]` nas quatro telas de grade |
| detalhe de evento com 300 caracteres sem espaço (lista de mods) esticava a linha | `overflow-wrap: anywhere` |
| 40 jogadores viravam um parágrafo único | 8 carinhas + "+32", com o total ao lado |
| nome de servidor comprido empurrava o estado para fora | `truncate` com `min-w-0`, estado com `shrink-0` |
| caminho e variáveis truncados sem como ler | `title` com o valor inteiro |
| avatar que falha deixava caixa quebrada | avatar desenhado (iniciais + cor do hash) no `onError` |
| log de 800 caracteres estourava a caixa | `break-words` no `<pre>` |

Depois das correções: **zero rolagem horizontal** em 390, 768 e 1440 nas seis
telas, medido com `scrollWidth` vs `clientWidth`.

## Texto e jargão

- "esperando o RCON responder" → "esperando o servidor ficar pronto";
  "SENHA DO RCON" → "senha de administração do servidor", com o termo técnico
  recolhido em "detalhes técnicos"; "RAM para a JVM" → "RAM do servidor";
  "recriar o container" → "recriar o servidor"; "MOTD" → "mensagem na lista do
  Minecraft"; "id / container" → "identificador". `loader` ficou, com uma linha
  explicando o que é.
- Seis textos vazados do rename corrigidos ("mais N **events**", "repita a
  **password**", "**players** por", "baixando **image**", "Criar **server**",
  "**Server** não está cadastrado").
- Quatro tipos de evento eram gravados em português e apareciam crus na tela
  (`painel_configurado`, `senha_trocada`, `token_criado`, `token_revogado`):
  agora são gravados em inglês e a migração 2 traduz o que ficou no banco.
- Nenhum texto do produto fala da máquina de ninguém: a dica de RAM usa o
  número que o Docker informa, a faixa de portas vem das opções, e o título da
  aba não cita máquina nenhuma.

## Onde eu discordei

1. **Ícones em pixel (pixelarticons).** Testei, está no painel, e a
   recomendação é **não** adotar como padrão: a grade de 24 unidades só fica
   nítida em 24 px (e em 12 px numa tela 2×). Nos 16–18 px que a interface usa,
   cada unidade cai em 0,67–0,75 de pixel e borra — ao lado de texto nítido.
   As quatro referências do Edu concordam: nelas o pixel está no avatar, no
   mascote e na textura, e os ícones de interface são de traço. Fica a chave em
   Ajustes para ele decidir vendo.
2. **Fundo pontilhado.** Tinha entrado seguindo a referência 03; o Edu olhou e
   não gostou. Saiu. O que dá o ar das referências é card flutuante com sombra
   suave, não textura no fundo.
3. **A `taste-skill` inteira.** Ela é afinada para site de empresa: hero de uma
   tela, foto grande, uma seção por rolagem, "uma ação principal por tela".
   Peguei dela tipografia (peso 400/500, tracking negativo em tamanho grande,
   sem peso leve abaixo de 20 px), ritmo e medida de linha. Ignorei o resto: o
   painel é ferramenta de uso diário, e densidade de informação aqui é
   qualidade, não poluição.
4. **Stagger na lista de servidores.** A `emil` descreve o efeito e a
   `choreograph` dá os tempos, mas a lista é redesenhada a cada atualização do
   SSE: escalonar a entrada faria a página inteira "respirar" a cada 5
   segundos. Só o card novo entra, uma vez.
