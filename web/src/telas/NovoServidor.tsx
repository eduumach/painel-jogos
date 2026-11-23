import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Check, ChevronRight } from "lucide-react";
import { api, type Campo, type Template } from "../api";
import {
  Aviso,
  Botao,
  Card,
  Entrada,
  Etiqueta,
  Selecao,
  TituloPagina,
  Vazio,
} from "../componentes/base";

/**
 * Novo servidor: escolher template → preencher → criar.
 *
 * Os campos do formulário vêm do template (dados), não do código: um jogo
 * novo aparece aqui sozinho quando o arquivo de template entra no binário.
 */
export function NovoServidor() {
  const navegar = useNavigate();
  const [templates, setTemplates] = useState<Template[] | null>(null);
  const [faixa, setFaixa] = useState<[number, number]>([25565, 25570]);
  const [escolhido, setEscolhido] = useState<Template | null>(null);
  const [valores, setValores] = useState<Record<string, string>>({});
  const [erro, setErro] = useState("");
  const [criando, setCriando] = useState(false);

  useEffect(() => {
    api
      .templates()
      .then((r) => {
        setTemplates(r.templates ?? []);
        setFaixa([r.porta_jogo_min, r.porta_jogo_max]);
      })
      .catch((e) => setErro(e instanceof Error ? e.message : String(e)));
  }, []);

  function escolher(t: Template) {
    setEscolhido(t);
    setErro("");
    const iniciais: Record<string, string> = {};
    for (const c of t.campos) iniciais[c.chave] = c.padrao ?? "";
    setValores(iniciais);
  }

  const idSugerido = useMemo(() => gerarId(valores["nome"] ?? ""), [valores]);

  async function criar(e: React.FormEvent) {
    e.preventDefault();
    if (!escolhido) return;
    setCriando(true);
    setErro("");
    try {
      const s = await api.criarServidor(escolhido.id, idSugerido, valores);
      navegar(`/servidor/${s.id}`);
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setCriando(false);
    }
  }

  if (!templates) return <Vazio>carregando…</Vazio>;

  if (!escolhido) {
    return (
      <>
        <TituloPagina
          titulo="Novo servidor"
          subtitulo="Escolha o jogo. Cada jogo é um arquivo de template dentro do painel — não precisa editar nada à mão."
        />
        {erro && (
          <div className="mb-4">
            <Aviso tom="atencao">{erro}</Aviso>
          </div>
        )}
        {templates.length === 0 ? (
          <Vazio>Nenhum template disponível neste binário.</Vazio>
        ) : (
          <div className="grid gap-3">
            {templates.map((t) => (
              <button
                key={t.id}
                onClick={() => escolher(t)}
                className="group rounded-card border border-borda bg-superficie p-5 text-left transition-colors hover:bg-elevada"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="min-w-0">
                    <p className="text-[15px] font-semibold tracking-[-0.01em]">
                      {t.nome}
                    </p>
                    <p className="mt-1 text-[13px] text-fraco">{t.descricao}</p>
                    <p className="mt-2 text-[12px] text-tenue">
                      {t.imagem}
                      {t.wake_on_connect && " · acorda quando alguém entra"}
                      {t.descoberta_jogadores?.length > 0 &&
                        ` · jogadores por ${t.descoberta_jogadores.join(" + ")}`}
                    </p>
                  </div>
                  <ChevronRight
                    size={16}
                    strokeWidth={1.75}
                    className="mt-1 shrink-0 text-tenue transition-transform group-hover:translate-x-0.5"
                  />
                </div>
              </button>
            ))}
          </div>
        )}
      </>
    );
  }

  return (
    <>
      <button
        onClick={() => setEscolhido(null)}
        className="mb-5 text-[12.5px] text-fraco hover:text-tinta"
      >
        ← outro jogo
      </button>
      <TituloPagina titulo={escolhido.nome} subtitulo={escolhido.descricao} />

      <form onSubmit={criar} className="grid gap-4">
        <Card className="p-5">
          <Etiqueta>configuração</Etiqueta>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            {escolhido.campos.map((c) => (
              <CampoDoTemplate
                key={c.chave}
                campo={c}
                valor={valores[c.chave] ?? ""}
                aoMudar={(v) => setValores((a) => ({ ...a, [c.chave]: v }))}
              />
            ))}
          </div>
        </Card>

        <Card className="p-5">
          <Etiqueta>como vai ficar</Etiqueta>
          <dl className="mt-3 space-y-1.5 text-[13px]">
            <Linha rotulo="id / container">
              {idSugerido ? (
                <code className="font-mono text-[12.5px]">
                  {idSugerido} · painel-{idSugerido}
                </code>
              ) : (
                <span className="text-tenue">preencha o nome</span>
              )}
            </Linha>
            <Linha rotulo="imagem">
              <code className="font-mono text-[12.5px]">{escolhido.imagem}</code>
            </Linha>
            <Linha rotulo="senha do RCON">
              <span className="text-fraco">
                gerada automaticamente e guardada no banco
              </span>
            </Linha>
          </dl>
          {Number(valores["porta"]) > 0 &&
            (Number(valores["porta"]) < faixa[0] ||
              Number(valores["porta"]) > faixa[1]) && (
              <div className="mt-4">
                <Aviso tom="atencao">
                  A porta {valores["porta"]} não está publicada no host (a faixa
                  é {faixa[0]}–{faixa[1]}). O servidor vai subir, mas ninguém de
                  fora da máquina consegue entrar até a porta ser publicada no
                  compose.yml.
                </Aviso>
              </div>
            )}
        </Card>

        {erro && <Aviso tom="atencao">{erro}</Aviso>}

        <div className="flex flex-wrap gap-2">
          <Botao
            type="submit"
            variacao="primario"
            icone={<Check size={14} strokeWidth={2} />}
            carregando={criando}
            disabled={!idSugerido}
          >
            Criar servidor
          </Botao>
          <Botao type="button" onClick={() => setEscolhido(null)}>
            Cancelar
          </Botao>
        </div>
        <p className="text-[12px] text-tenue">
          Criar não liga nada: o servidor nasce dormindo. A pasta de dados é
          criada vazia e o container só aparece na primeira vez que ele subir.
        </p>
      </form>
    </>
  );
}

function Linha({
  rotulo,
  children,
}: {
  rotulo: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-2">
      <dt className="text-fraco">{rotulo}</dt>
      <dd className="min-w-0 truncate">{children}</dd>
    </div>
  );
}

function CampoDoTemplate({
  campo,
  valor,
  aoMudar,
}: {
  campo: Campo;
  valor: string;
  aoMudar: (v: string) => void;
}) {
  if (campo.tipo === "opcao") {
    return (
      <Selecao
        rotulo={campo.rotulo}
        ajuda={campo.ajuda}
        opcoes={campo.opcoes ?? []}
        value={valor}
        onChange={(e) => aoMudar(e.target.value)}
      />
    );
  }
  if (campo.tipo === "booleano") {
    return (
      <Selecao
        rotulo={campo.rotulo}
        ajuda={campo.ajuda}
        opcoes={["false", "true"]}
        value={valor || "false"}
        onChange={(e) => aoMudar(e.target.value)}
      />
    );
  }
  return (
    <Entrada
      rotulo={campo.rotulo}
      ajuda={campo.ajuda}
      type={campo.tipo === "numero" ? "number" : "text"}
      min={campo.min}
      max={campo.max}
      required={campo.obrigatorio}
      value={valor}
      onChange={(e) => aoMudar(e.target.value)}
      className={campo.chave === "whitelist" ? "sm:col-span-2" : undefined}
    />
  );
}

/** Mesma regra do lado do Go, para a tela mostrar o id de verdade. */
function gerarId(nome: string): string {
  return nome
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 31)
    .replace(/-+$/, "");
}
