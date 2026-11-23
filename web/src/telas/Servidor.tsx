import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Eye, Play, RefreshCw, RotateCcw, Square, Trash2 } from "lucide-react";
import { api, type Servidor, type Sessao } from "../api";
import {
  Aviso,
  Botao,
  Campo,
  Card,
  Entrada,
  Estado as Bolinha,
  Etiqueta,
  Interruptor,
  Pastilha,
  TituloPagina,
  Vazio,
} from "../componentes/base";
import { LinhasSessao } from "../componentes/LinhasSessao";
import { duracao } from "../formato";
import type { Estado } from "../api";

export function TelaServidor({
  estado,
  recarregar,
}: {
  estado: Estado | null;
  recarregar: () => void;
}) {
  const { id = "" } = useParams();
  const s = estado?.servidores.find((x) => x.id === id);
  const [sessoes, setSessoes] = useState<Sessao[]>([]);

  const buscarSessoes = useCallback(() => {
    api
      .sessoesDoServidor(id, 60)
      .then((r) => setSessoes(r.sessoes ?? []))
      .catch(() => setSessoes([]));
  }, [id]);

  useEffect(() => {
    buscarSessoes();
    const t = setInterval(buscarSessoes, 10000);
    return () => clearInterval(t);
  }, [buscarSessoes]);

  if (!estado) return <Vazio>carregando…</Vazio>;
  if (!s) return <Vazio>Servidor “{id}” não está cadastrado.</Vazio>;

  return (
    <>
      <Link
        to="/"
        className="mb-5 inline-flex items-center gap-1.5 text-[12.5px] text-fraco hover:text-tinta"
      >
        <ArrowLeft size={14} strokeWidth={1.75} />
        servidores
      </Link>

      <TituloPagina
        titulo={s.nome}
        subtitulo={`${s.jogo} · ${s.imagem}`}
        acoes={
          <div className="flex items-center gap-2.5">
            {s.demo && <Pastilha>demonstração</Pastilha>}
            <Bolinha estado={s.estado} acao={s.acao} tamanho="grande" />
          </div>
        }
      />

      <div className="grid gap-4">
        {s.demo && (
          <Aviso>
            Servidor de demonstração: existe só para mostrar a interface
            preenchida. O controlador não liga container por causa dele.
          </Aviso>
        )}
        {!s.porta_publicada && (
          <Aviso tom="atencao">
            A porta {s.porta_jogo} não está publicada no host (faixa{" "}
            {estado.sistema.porta_jogo_min}–{estado.sistema.porta_jogo_max}).
            Ninguém de fora desta máquina consegue entrar até ela ser publicada
            no compose.yml.
          </Aviso>
        )}

        <Card className="p-5">
          <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-4">
            <Campo rotulo="no ar há">
              {s.uptime_seg > 0 ? duracao(s.uptime_seg) : "—"}
            </Campo>
            <Campo rotulo="RAM">
              {s.mem_mb > 0 ? `${s.mem_mb.toFixed(0)} MB` : "—"}
            </Campo>
            <Campo rotulo="jogadores">
              {s.estado === "no_ar"
                ? `${s.jogadores.length}${s.max_jogadores ? ` / ${s.max_jogadores}` : ""}`
                : "—"}
            </Campo>
            <Campo rotulo={s.carencia_restante_seg > 0 ? "carência" : "vazio há"}>
              {s.estado !== "no_ar"
                ? "—"
                : s.carencia_restante_seg > 0
                  ? `${duracao(s.carencia_restante_seg)} sem desligar`
                  : duracao(s.vazio_ha_seg)}
            </Campo>
          </dl>
          <Acoes s={s} aoAgir={recarregar} className="mt-5" />
        </Card>

        {s.estado === "no_ar" && (
          <Card className="p-5">
            <Etiqueta>conectados agora</Etiqueta>
            {s.jogadores.length === 0 ? (
              <p className="mt-2 text-[13px] text-tenue">
                ninguém — desliga sozinho depois de {s.minutos_inatividade} min
                vazio
              </p>
            ) : (
              <ul className="mt-2.5 flex flex-wrap gap-2">
                {s.jogadores.map((j) => (
                  <li
                    key={j}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-borda px-2.5 py-1 text-[13px]"
                  >
                    <span className="size-1.5 rounded-full bg-noar" />
                    {j}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        )}

        <Whitelist s={s} aoMudar={recarregar} />
        <Ajustes s={s} aoMudar={recarregar} />
        <Logs id={s.id} />

        <Card className="p-5">
          <Etiqueta>histórico de sessões</Etiqueta>
          <div className="mt-3">
            <LinhasSessao sessoes={sessoes} mostrarServidor={false} limite={12} />
          </div>
        </Card>

        <Perigo s={s} />
      </div>
    </>
  );
}

/* --------------------------------------------------------------- ações */

export function Acoes({
  s,
  aoAgir,
  className = "",
}: {
  s: Servidor;
  aoAgir: () => void;
  className?: string;
}) {
  const [emCurso, setEmCurso] = useState<string | null>(null);
  const [erro, setErro] = useState("");
  const ocupado = s.acao !== "" || emCurso !== null;

  async function agir(acao: "ligar" | "parar" | "reiniciar") {
    setEmCurso(acao);
    setErro("");
    try {
      await api.acao(s.id, acao);
      aoAgir();
    } catch (e) {
      setErro(e instanceof Error ? e.message : String(e));
    } finally {
      setEmCurso(null);
    }
  }

  const desligado = s.estado === "parado";

  return (
    <div className={className}>
      <div className="flex flex-wrap gap-2">
        {desligado ? (
          <Botao
            variacao="primario"
            icone={<Play size={14} strokeWidth={2} />}
            carregando={emCurso === "ligar" || s.acao === "ligando" || s.acao === "preparando"}
            disabled={ocupado || s.demo}
            onClick={() => agir("ligar")}
          >
            Ligar
          </Botao>
        ) : (
          <>
            <Botao
              icone={<Square size={13} strokeWidth={2} />}
              carregando={emCurso === "parar" || s.acao === "parando"}
              disabled={ocupado || s.demo}
              onClick={() => agir("parar")}
            >
              Desligar
            </Botao>
            <Botao
              icone={<RotateCcw size={14} strokeWidth={1.9} />}
              carregando={emCurso === "reiniciar" || s.acao === "reiniciando"}
              disabled={ocupado || s.demo}
              onClick={() => agir("reiniciar")}
            >
              Reiniciar
            </Botao>
          </>
        )}
        {s.estado === "subindo" && (
          <span className="self-center text-[12.5px] text-fraco">
            esperando o RCON responder — costuma levar de 30s a 2 min
          </span>
        )}
      </div>
      {erro && <p className="mt-2 text-[12.5px] text-alerta">{erro}</p>}
    </div>
  );
}

/* ----------------------------------------------------------- whitelist */

function Whitelist({ s, aoMudar }: { s: Servidor; aoMudar: () => void }) {
  const [texto, setTexto] = useState(s.whitelist.join(", "));
  const [salvando, setSalvando] = useState(false);
  const [erro, setErro] = useState("");
  const [salvo, setSalvo] = useState(false);
  const original = s.whitelist.join(", ");
  const mudou = texto.trim() !== original.trim();

  useEffect(() => {
    setTexto(s.whitelist.join(", "));
  }, [s.whitelist]);

  async function salvar() {
    setSalvando(true);
    setErro("");
    setSalvo(false);
    try {
      const nomes = texto
        .split(/[,;\n]/)
        .map((n) => n.trim())
        .filter(Boolean);
      await api.editarServidor(s.id, { whitelist: nomes });
      setSalvo(true);
      aoMudar();
    } catch (e) {
      setErro(e instanceof Error ? e.message : String(e));
    } finally {
      setSalvando(false);
    }
  }

  return (
    <Card className="p-5">
      <Etiqueta>quem pode jogar</Etiqueta>
      <p className="mt-2 text-[12.5px] leading-relaxed text-fraco">
        Esta lista faz duas coisas: vai para o <code>whitelist.json</code> do
        servidor e decide quem consegue <strong>acordar</strong> o servidor
        dormindo. Lista vazia significa ninguém — de propósito, porque a porta
        do jogo fica aberta para a internet.
      </p>

      {s.whitelist.length === 0 && (
        <div className="mt-3">
          <Aviso tom="atencao">
            Whitelist vazia: ninguém acorda e ninguém entra neste servidor.
          </Aviso>
        </div>
      )}

      {s.whitelist.length > 0 && (
        <ul className="mt-3 flex flex-wrap gap-1.5">
          {s.whitelist.map((n) => (
            <li
              key={n}
              className="rounded-lg border border-borda px-2 py-0.5 text-[12.5px]"
            >
              {n}
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4">
        <Entrada
          rotulo="nicks separados por vírgula"
          value={texto}
          onChange={(e) => {
            setTexto(e.target.value);
            setSalvo(false);
          }}
          placeholder="Edu, Rafa, Bia"
          ajuda={
            s.estado === "no_ar"
              ? "Com o servidor no ar, a mudança é aplicada na hora por RCON."
              : undefined
          }
        />
      </div>
      {erro && <p className="mt-2 text-[12.5px] text-alerta">{erro}</p>}
      <div className="mt-3 flex items-center gap-3">
        <Botao
          variacao="primario"
          carregando={salvando}
          disabled={!mudou || s.demo}
          onClick={salvar}
        >
          Salvar whitelist
        </Botao>
        {salvo && !mudou && (
          <span className="text-[12.5px] text-noar">salva</span>
        )}
      </div>
    </Card>
  );
}

/* ------------------------------------------------------------- ajustes */

function Ajustes({ s, aoMudar }: { s: Servidor; aoMudar: () => void }) {
  const [nome, setNome] = useState(s.nome);
  const [inativo, setInativo] = useState(String(s.minutos_inatividade));
  const [carencia, setCarencia] = useState(String(s.minutos_carencia));
  const [memoria, setMemoria] = useState(s.memoria);
  const [motd, setMotd] = useState(s.motd_dormindo);
  const [salvando, setSalvando] = useState(false);
  const [erro, setErro] = useState("");
  const [precisaRecriar, setPrecisaRecriar] = useState(false);
  const [rcon, setRcon] = useState<string | null>(null);

  useEffect(() => {
    setNome(s.nome);
    setInativo(String(s.minutos_inatividade));
    setCarencia(String(s.minutos_carencia));
    setMemoria(s.memoria);
    setMotd(s.motd_dormindo);
  }, [s.nome, s.minutos_inatividade, s.minutos_carencia, s.memoria, s.motd_dormindo]);

  async function salvar(e: React.FormEvent) {
    e.preventDefault();
    setSalvando(true);
    setErro("");
    try {
      const r = await api.editarServidor(s.id, {
        nome,
        memoria,
        motd_dormindo: motd,
        minutos_inatividade: Number(inativo),
        minutos_carencia: Number(carencia),
      });
      setPrecisaRecriar(r.precisa_recriar);
      aoMudar();
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setSalvando(false);
    }
  }

  return (
    <Card className="p-5">
      <Etiqueta>configurações</Etiqueta>
      <form onSubmit={salvar} className="mt-4 grid gap-4 sm:grid-cols-2">
        <Entrada rotulo="nome" value={nome} onChange={(e) => setNome(e.target.value)} />
        <Entrada
          rotulo="RAM da JVM"
          value={memoria}
          onChange={(e) => setMemoria(e.target.value)}
          ajuda="só vale no próximo container"
        />
        <Entrada
          rotulo="desliga vazio após (min)"
          type="number"
          min={1}
          value={inativo}
          onChange={(e) => setInativo(e.target.value)}
        />
        <Entrada
          rotulo="carência pós-ligada (min)"
          type="number"
          min={1}
          value={carencia}
          onChange={(e) => setCarencia(e.target.value)}
          ajuda="não desliga nesses primeiros minutos"
        />
        <Entrada
          rotulo="MOTD dormindo"
          value={motd}
          onChange={(e) => setMotd(e.target.value)}
          className="sm:col-span-2"
        />
        <div className="sm:col-span-2">
          <Botao type="submit" variacao="primario" carregando={salvando} disabled={s.demo}>
            Salvar
          </Botao>
        </div>
      </form>

      {erro && <p className="mt-3 text-[12.5px] text-alerta">{erro}</p>}
      {precisaRecriar && (
        <div className="mt-4">
          <Aviso tom="atencao">
            Salvo — mas RAM, imagem e variáveis do jogo só mudam quando o
            container é recriado. O mundo e o histórico não se perdem nisso.
          </Aviso>
        </div>
      )}

      <div className="mt-5 space-y-4 border-t border-borda pt-4">
        <Interruptor
          rotulo="Sempre ligado"
          descricao="Ignora o auto-desligar e religa sozinho se cair."
          ligado={s.sempre_ligado}
          desabilitado={s.demo}
          aoTrocar={async (v) => {
            await api.editarServidor(s.id, { sempre_ligado: v });
            aoMudar();
          }}
        />
        <Interruptor
          rotulo="Acordar quando alguém entrar"
          descricao="Responde a lista de servidores com “dormindo” e liga no login de quem está na whitelist."
          ligado={s.wake_on_connect}
          desabilitado={s.demo}
          aoTrocar={async (v) => {
            await api.editarServidor(s.id, { wake_on_connect: v });
            aoMudar();
          }}
        />
      </div>

      <dl className="mt-5 grid grid-cols-2 gap-x-8 gap-y-4 border-t border-borda pt-4 sm:grid-cols-3">
        <Campo rotulo="porta do jogo">{s.porta_jogo || "—"}</Campo>
        <Campo rotulo="pasta de dados">{s.pasta_dados}</Campo>
        <Campo rotulo="container">painel-{s.id}</Campo>
        <div className="sm:col-span-3">
          <Etiqueta>variáveis do jogo</Etiqueta>
          <ul className="mt-1.5 flex flex-wrap gap-1.5">
            {Object.entries(s.env).map(([k, v]) => (
              <li
                key={k}
                className="rounded-md border border-borda px-1.5 py-0.5 font-mono text-[11.5px] text-fraco"
              >
                {k}={v}
              </li>
            ))}
          </ul>
        </div>
        <div className="sm:col-span-3">
          <Etiqueta>senha do RCON</Etiqueta>
          <div className="mt-1.5 flex items-center gap-2">
            <code className="font-mono text-[12.5px] text-fraco">
              {rcon ?? "••••••••••••"}
            </code>
            {!rcon && (
              <Botao
                icone={<Eye size={13} strokeWidth={1.9} />}
                onClick={async () => {
                  const r = await api.rconSenha(s.id);
                  setRcon(r.rcon_senha);
                }}
                className="h-7 px-2 text-[12px]"
              >
                ver
              </Botao>
            )}
          </div>
          <p className="mt-1 text-[12px] text-tenue">
            Gerada pelo painel. O RCON escuta só na rede do Docker, nunca no
            host.
          </p>
        </div>
      </dl>
    </Card>
  );
}

/* --------------------------------------------------------------- perigo */

function Perigo({ s }: { s: Servidor }) {
  const navegar = useNavigate();
  const [confirmar, setConfirmar] = useState(false);
  const [trabalhando, setTrabalhando] = useState(false);
  const [erro, setErro] = useState("");
  const [recriando, setRecriando] = useState(false);

  return (
    <Card className="p-5">
      <Etiqueta>manutenção</Etiqueta>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="text-[13px] font-medium">Recriar o container</p>
          <p className="text-[12.5px] text-fraco">
            Aplica RAM, imagem e variáveis novas. A pasta de dados (o mundo) e
            o histórico de sessões não se perdem.
          </p>
        </div>
        <Botao
          icone={<RefreshCw size={14} strokeWidth={1.9} />}
          carregando={recriando}
          disabled={s.demo || s.acao !== ""}
          onClick={async () => {
            setRecriando(true);
            setErro("");
            try {
              await api.acao(s.id, "recriar");
            } catch (e) {
              setErro(e instanceof Error ? e.message : String(e));
            } finally {
              setRecriando(false);
            }
          }}
        >
          Recriar
        </Botao>
      </div>

      <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-borda pt-4">
        <div className="min-w-0">
          <p className="text-[13px] font-medium">Remover do painel</p>
          <p className="text-[12.5px] text-fraco">
            Apaga o cadastro e o container. <strong>A pasta de dados fica
            onde está</strong> — o painel nunca apaga mundo de jogo.
          </p>
        </div>
        {confirmar ? (
          <div className="flex gap-2">
            <Botao
              variacao="primario"
              carregando={trabalhando}
              onClick={async () => {
                setTrabalhando(true);
                setErro("");
                try {
                  await api.removerServidor(s.id);
                  navegar("/");
                } catch (e) {
                  setErro(e instanceof Error ? e.message : String(e));
                  setTrabalhando(false);
                }
              }}
            >
              Confirmar
            </Botao>
            <Botao onClick={() => setConfirmar(false)}>Cancelar</Botao>
          </div>
        ) : (
          <Botao
            icone={<Trash2 size={14} strokeWidth={1.9} />}
            onClick={() => setConfirmar(true)}
          >
            Remover
          </Botao>
        )}
      </div>
      {erro && <p className="mt-3 text-[12.5px] text-alerta">{erro}</p>}
    </Card>
  );
}

/* ----------------------------------------------------------------- logs */

function Logs({ id }: { id: string }) {
  const [linhas, setLinhas] = useState<string[]>([]);
  const [aviso, setAviso] = useState("");
  const [seguir, setSeguir] = useState(true);
  const caixa = useRef<HTMLPreElement>(null);

  useEffect(() => {
    let vivo = true;
    const buscar = async () => {
      try {
        const r = await api.logs(id, 300);
        if (!vivo) return;
        setLinhas(r.linhas ?? []);
        setAviso(r.aviso ?? "");
      } catch {
        /* a próxima volta tenta de novo */
      }
    };
    buscar();
    const t = setInterval(buscar, 3000);
    return () => {
      vivo = false;
      clearInterval(t);
    };
  }, [id]);

  useEffect(() => {
    if (seguir && caixa.current) {
      caixa.current.scrollTop = caixa.current.scrollHeight;
    }
  }, [linhas, seguir]);

  return (
    <Card className="overflow-hidden">
      <div className="flex items-center justify-between gap-3 px-5 pt-5 pb-3">
        <Etiqueta>logs do container</Etiqueta>
        <label className="flex items-center gap-1.5 text-[12px] text-fraco">
          <input
            type="checkbox"
            checked={seguir}
            onChange={(e) => setSeguir(e.target.checked)}
            className="accent-current"
          />
          seguir o fim
        </label>
      </div>
      {aviso && <p className="px-5 pb-3 text-[12.5px] text-tenue">{aviso}</p>}
      <pre
        ref={caixa}
        className="max-h-[22rem] overflow-auto border-t border-borda bg-elevada px-5 py-4 font-mono text-[11.5px] leading-[1.65] whitespace-pre-wrap text-fraco"
      >
        {linhas.length ? linhas.join("\n") : "sem logs ainda"}
      </pre>
    </Card>
  );
}
