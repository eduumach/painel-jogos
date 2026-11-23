import { useEffect, useState } from "react";
import { Copy, KeyRound, Plus, Trash2 } from "lucide-react";
import { api, type Estado, type Servidor } from "../api";
import {
  Aviso,
  Botao,
  Campo,
  Card,
  Entrada,
  Etiqueta,
  Interruptor,
  Pastilha,
  Selecao,
  TituloPagina,
  Vazio,
} from "../componentes/base";
import { dataHora, gb } from "../formato";

export function Configuracoes({
  estado,
  recarregar,
}: {
  estado: Estado | null;
  recarregar: () => void;
}) {
  if (!estado) return <Vazio>carregando…</Vazio>;
  const { sistema, servidores } = estado;

  return (
    <>
      <TituloPagina
        titulo="Configurações"
        subtitulo="Tudo aqui é guardado no banco. Não existe arquivo de configuração para editar."
      />

      <div className="grid gap-4">
        <Card className="p-5">
          <Etiqueta>servidores</Etiqueta>
          {servidores.length === 0 ? (
            <Vazio>Nenhum servidor cadastrado.</Vazio>
          ) : (
            <ul className="mt-3 divide-y divide-borda">
              {servidores.map((s) => (
                <LinhaServidor key={s.id} s={s} aoMudar={recarregar} />
              ))}
            </ul>
          )}
        </Card>

        <TrocarSenha />
        <Tokens />

        <Card className="p-5">
          <Etiqueta>esta máquina</Etiqueta>
          <dl className="mt-3 grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3">
            <Campo rotulo="RAM total">
              {sistema.host_ram_total_mb > 0 ? gb(sistema.host_ram_total_mb) : "—"}
            </Campo>
            <Campo rotulo="RAM livre">
              {sistema.host_ram_livre_mb > 0 ? gb(sistema.host_ram_livre_mb) : "—"}
            </Campo>
            <Campo rotulo="docker">{sistema.docker_versao || "—"}</Campo>
            <Campo rotulo="RAM do controlador">
              {sistema.controlador_rss_mb.toFixed(0)} MB
            </Campo>
            <Campo rotulo="goroutines">{sistema.controlador_goroutines}</Campo>
            <Campo rotulo="sistema">{sistema.sistema}</Campo>
            <Campo rotulo="pasta de dados">{sistema.pasta_dados}</Campo>
            <Campo rotulo="rede docker">{sistema.rede_docker}</Campo>
            <Campo rotulo="versão">{sistema.versao}</Campo>
          </dl>
        </Card>

        <Card className="p-5">
          <Etiqueta>precisa reiniciar o painel</Etiqueta>
          <p className="mt-2 text-[13px] leading-relaxed text-fraco">
            A porta do painel ({sistema.porta_painel}) e a pasta de dados vêm da
            linha de comando, não do banco — mudar isso exige reiniciar o
            processo com <code className="font-mono">--porta</code> ou{" "}
            <code className="font-mono">--dados</code>. O painel não finge que
            aplicou algo que depende de reinício.
          </p>
          <p className="mt-2 text-[12.5px] text-tenue">
            Portas de jogo publicadas no host: {sistema.porta_jogo_min}–
            {sistema.porta_jogo_max}. Para usar outra, publique no{" "}
            <code className="font-mono">compose.yml</code> e suba de novo.
          </p>
        </Card>
      </div>
    </>
  );
}

function LinhaServidor({ s, aoMudar }: { s: Servidor; aoMudar: () => void }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="flex items-center gap-2 text-[13px] font-medium">
          {s.nome}
          {s.demo && <Pastilha>demonstração</Pastilha>}
        </p>
        <p className="text-[12.5px] text-tenue">
          desliga vazio após {s.minutos_inatividade} min · carência{" "}
          {s.minutos_carencia} min · {s.memoria} ·{" "}
          {s.whitelist.length === 0
            ? "whitelist vazia"
            : `${s.whitelist.length} na whitelist`}
        </p>
      </div>
      <div className="w-full max-w-[14rem]">
        <Interruptor
          rotulo="Sempre ligado"
          ligado={s.sempre_ligado}
          desabilitado={s.demo}
          aoTrocar={async (v) => {
            await api.editarServidor(s.id, { sempre_ligado: v });
            aoMudar();
          }}
        />
      </div>
    </li>
  );
}

function TrocarSenha() {
  const [atual, setAtual] = useState("");
  const [nova, setNova] = useState("");
  const [repetir, setRepetir] = useState("");
  const [erro, setErro] = useState("");
  const [ok, setOk] = useState(false);
  const [enviando, setEnviando] = useState(false);

  async function enviar(e: React.FormEvent) {
    e.preventDefault();
    setErro("");
    setOk(false);
    if (nova !== repetir) {
      setErro("as duas senhas novas não são iguais");
      return;
    }
    setEnviando(true);
    try {
      await api.trocarSenha(atual, nova);
      setOk(true);
      setAtual("");
      setNova("");
      setRepetir("");
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setEnviando(false);
    }
  }

  return (
    <Card className="p-5">
      <Etiqueta>senha do painel</Etiqueta>
      <form onSubmit={enviar} className="mt-4 grid gap-4 sm:grid-cols-3">
        <Entrada
          rotulo="senha atual"
          type="password"
          autoComplete="current-password"
          value={atual}
          onChange={(e) => setAtual(e.target.value)}
        />
        <Entrada
          rotulo="senha nova"
          type="password"
          autoComplete="new-password"
          value={nova}
          onChange={(e) => setNova(e.target.value)}
        />
        <Entrada
          rotulo="repita a nova"
          type="password"
          autoComplete="new-password"
          value={repetir}
          onChange={(e) => setRepetir(e.target.value)}
        />
        <div className="sm:col-span-3 flex items-center gap-3">
          <Botao
            type="submit"
            variacao="primario"
            carregando={enviando}
            disabled={!atual || !nova}
          >
            Trocar senha
          </Botao>
          {ok && (
            <span className="text-[12.5px] text-noar">
              trocada — as outras sessões foram derrubadas
            </span>
          )}
        </div>
      </form>
      {erro && <p className="mt-3 text-[12.5px] text-alerta">{erro}</p>}
    </Card>
  );
}

interface TokenVista {
  id: number;
  nome: string;
  prefixo: string;
  escopo: string;
  criado_em: number;
  usado_em: number | null;
  revogado: boolean;
}

const explicacaoEscopo: Record<string, string> = {
  ler: "só ver estado, jogadores e logs",
  operar: "ver + ligar, desligar e reiniciar",
  administrar: "tudo, inclusive criar e remover servidor",
};

function Tokens() {
  const [tokens, setTokens] = useState<TokenVista[] | null>(null);
  const [escopos, setEscopos] = useState<string[]>(["ler", "operar", "administrar"]);
  const [nome, setNome] = useState("");
  const [escopo, setEscopo] = useState("ler");
  const [novo, setNovo] = useState<string | null>(null);
  const [erro, setErro] = useState("");
  const [criando, setCriando] = useState(false);

  async function buscar() {
    try {
      const r = await fetch("/api/tokens").then((x) => x.json());
      setTokens(r.tokens ?? []);
      if (r.escopos) setEscopos(r.escopos);
    } catch {
      setTokens([]);
    }
  }

  useEffect(() => {
    buscar();
  }, []);

  async function criar(e: React.FormEvent) {
    e.preventDefault();
    setCriando(true);
    setErro("");
    setNovo(null);
    try {
      const r = await fetch("/api/tokens", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ nome, escopo }),
      });
      const corpo = await r.json();
      if (!r.ok) throw new Error(corpo?.erro ?? `HTTP ${r.status}`);
      setNovo(corpo.valor);
      setNome("");
      await buscar();
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setCriando(false);
    }
  }

  return (
    <Card className="p-5">
      <Etiqueta>tokens de acesso</Etiqueta>
      <p className="mt-2 text-[12.5px] leading-relaxed text-fraco">
        Para o que não é navegador: scripts, o cliente de um amigo, e o
        servidor MCP que vem na fase 2. Use no cabeçalho{" "}
        <code className="font-mono">Authorization: Bearer …</code>. O painel
        guarda só o hash.
      </p>

      {novo && (
        <div className="mt-4 rounded-lg border border-borda bg-elevada p-3">
          <p className="text-[12px] font-medium text-tinta">
            Token criado — copie agora, ele não aparece de novo:
          </p>
          <div className="mt-2 flex items-center gap-2">
            <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fraco">
              {novo}
            </code>
            <Botao
              icone={<Copy size={13} strokeWidth={1.9} />}
              className="h-7 px-2 text-[12px]"
              onClick={() => navigator.clipboard?.writeText(novo)}
            >
              copiar
            </Botao>
          </div>
        </div>
      )}

      <form onSubmit={criar} className="mt-4 grid gap-3 sm:grid-cols-[1fr_auto_auto] sm:items-end">
        <Entrada
          rotulo="nome do token"
          value={nome}
          onChange={(e) => setNome(e.target.value)}
          placeholder="mcp do claude code"
        />
        <Selecao
          rotulo="escopo"
          opcoes={escopos}
          value={escopo}
          onChange={(e) => setEscopo(e.target.value)}
          ajuda={explicacaoEscopo[escopo]}
        />
        <Botao
          type="submit"
          variacao="primario"
          icone={<Plus size={14} strokeWidth={2} />}
          carregando={criando}
          disabled={!nome}
        >
          Criar
        </Botao>
      </form>
      {erro && <p className="mt-2 text-[12.5px] text-alerta">{erro}</p>}

      {tokens && tokens.length > 0 && (
        <ul className="mt-5 divide-y divide-borda border-t border-borda pt-1">
          {tokens.map((t) => (
            <li
              key={t.id}
              className="flex flex-wrap items-center justify-between gap-3 py-2.5"
            >
              <div className="min-w-0">
                <p className="flex items-center gap-2 text-[13px] font-medium">
                  <KeyRound size={13} strokeWidth={1.9} className="text-tenue" />
                  {t.nome}
                  {t.revogado && <Pastilha>revogado</Pastilha>}
                </p>
                <p className="text-[12px] text-tenue">
                  <code className="font-mono">{t.prefixo}…</code> · {t.escopo} ·
                  criado {dataHora(t.criado_em)}
                  {t.usado_em ? ` · usado ${dataHora(t.usado_em)}` : " · nunca usado"}
                </p>
              </div>
              {!t.revogado && (
                <Botao
                  icone={<Trash2 size={13} strokeWidth={1.9} />}
                  className="h-7 px-2 text-[12px]"
                  onClick={async () => {
                    await fetch(`/api/tokens/${t.id}`, { method: "DELETE" });
                    buscar();
                  }}
                >
                  revogar
                </Botao>
              )}
            </li>
          ))}
        </ul>
      )}

      {tokens?.length === 0 && (
        <div className="mt-4">
          <Aviso>Nenhum token criado ainda.</Aviso>
        </div>
      )}
    </Card>
  );
}
