import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { EstadoServidor } from "../api";

function juntar(...cs: (string | false | undefined)[]) {
  return cs.filter(Boolean).join(" ");
}

/* ------------------------------------------------------------------ botões */

type VariacaoBotao = "primario" | "secundario";

interface PropsBotao extends ButtonHTMLAttributes<HTMLButtonElement> {
  variacao?: VariacaoBotao;
  icone?: ReactNode;
  carregando?: boolean;
}

export function Botao({
  variacao = "secundario",
  icone,
  carregando,
  children,
  className,
  disabled,
  ...resto
}: PropsBotao) {
  const base =
    "inline-flex h-9 items-center justify-center gap-1.5 rounded-lg px-3.5 " +
    "text-[13px] font-medium whitespace-nowrap transition-colors " +
    "disabled:cursor-not-allowed";
  // Desabilitado vira contorno apagado em vez de bloco cinza: um botão preto
  // com opacidade parece defeito, não "indisponível".
  const estilos: Record<VariacaoBotao, string> = {
    primario:
      "bg-contraste text-contraste-tinta hover:opacity-85 active:opacity-75 " +
      "disabled:border disabled:border-borda disabled:bg-transparent disabled:text-tenue",
    secundario:
      "border border-borda text-tinta hover:bg-realce active:bg-elevada " +
      "disabled:text-tenue disabled:opacity-60",
  };
  return (
    <button
      {...resto}
      disabled={disabled || carregando}
      className={juntar(base, estilos[variacao], className)}
    >
      {carregando ? <Girando /> : icone}
      {children}
    </button>
  );
}

function Girando() {
  return (
    <span
      aria-hidden
      className="size-3.5 animate-spin rounded-full border-[1.5px] border-current border-t-transparent"
    />
  );
}

/* ------------------------------------------------------------------- cards */

export function Card({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={juntar(
        "rounded-card border border-borda bg-superficie",
        className,
      )}
    >
      {children}
    </div>
  );
}

/* --------------------------------------------------------- estado: bolinha */

const rotulos: Record<EstadoServidor, string> = {
  no_ar: "no ar",
  parado: "dormindo",
  subindo: "subindo",
  parando: "parando",
};

const cores: Record<EstadoServidor, string> = {
  no_ar: "bg-noar",
  parado: "bg-dormindo",
  subindo: "bg-espera",
  parando: "bg-espera",
};

const corTexto: Record<EstadoServidor, string> = {
  no_ar: "text-noar",
  parado: "text-fraco",
  subindo: "text-espera",
  parando: "text-espera",
};

/**
 * Estado é a informação mais importante da tela: bolinha + rótulo, grande.
 * Subindo e parando pulsam, para ficar claro que é transitório.
 */
export function Estado({
  estado,
  acao,
  tamanho = "normal",
}: {
  estado: EstadoServidor;
  acao?: string;
  tamanho?: "normal" | "grande";
}) {
  const transitorio = estado === "subindo" || estado === "parando";
  const texto =
    acao === "preparando" ? "baixando imagem" : (rotulos[estado] ?? estado);
  return (
    <span
      className={juntar(
        "inline-flex items-center gap-2 font-medium",
        corTexto[estado],
        tamanho === "grande" ? "text-[15px]" : "text-[13px]",
      )}
    >
      <span
        className={juntar(
          "rounded-full",
          cores[estado],
          tamanho === "grande" ? "size-2.5" : "size-2",
          transitorio && "pulsando",
        )}
      />
      {texto}
    </span>
  );
}

/* ----------------------------------------------------------------- rótulos */

export function Etiqueta({ children }: { children: ReactNode }) {
  return (
    <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
      {children}
    </span>
  );
}

export function Campo({
  rotulo,
  children,
}: {
  rotulo: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Etiqueta>{rotulo}</Etiqueta>
      <div className="truncate text-[13px] text-tinta">{children}</div>
    </div>
  );
}

export function Vazio({ children }: { children: ReactNode }) {
  return (
    <p className="px-1 py-8 text-center text-[13px] text-tenue">{children}</p>
  );
}

export function TituloPagina({
  titulo,
  subtitulo,
  acoes,
}: {
  titulo: string;
  subtitulo?: string;
  acoes?: ReactNode;
}) {
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-[22px] font-semibold tracking-[-0.01em] text-tinta">
          {titulo}
        </h1>
        {subtitulo && (
          <p className="mt-1 text-[13px] text-fraco">{subtitulo}</p>
        )}
      </div>
      {acoes}
    </header>
  );
}

/** Barra fina de proporção, sem cor saturada. */
export function Barra({ fracao }: { fracao: number }) {
  const pct = Math.min(100, Math.max(0, fracao * 100));
  return (
    <div className="h-1 w-full overflow-hidden rounded-full bg-borda">
      <div
        className="h-full rounded-full bg-fraco transition-[width] duration-500"
        style={{ width: `${pct}%` }}
      />
    </div>
  );
}

/* ------------------------------------------------------------------ campos */

export function Entrada({
  rotulo,
  ajuda,
  erro,
  className,
  ...resto
}: React.InputHTMLAttributes<HTMLInputElement> & {
  rotulo: string;
  ajuda?: string;
  erro?: string;
}) {
  return (
    <label className="block">
      <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {rotulo}
      </span>
      <input
        {...resto}
        className={juntar(
          "mt-1.5 h-9 w-full rounded-lg border bg-superficie px-3 text-[13.5px] text-tinta placeholder:text-tenue",
          erro ? "border-alerta" : "border-borda",
          className,
        )}
      />
      {ajuda && !erro && (
        <span className="mt-1 block text-[12px] text-tenue">{ajuda}</span>
      )}
      {erro && <span className="mt-1 block text-[12px] text-alerta">{erro}</span>}
    </label>
  );
}

export function Selecao({
  rotulo,
  ajuda,
  opcoes,
  className,
  ...resto
}: React.SelectHTMLAttributes<HTMLSelectElement> & {
  rotulo: string;
  ajuda?: string;
  opcoes: string[];
}) {
  return (
    <label className="block">
      <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {rotulo}
      </span>
      <select
        {...resto}
        className={juntar(
          "mt-1.5 h-9 w-full rounded-lg border border-borda bg-superficie px-2.5 text-[13.5px] text-tinta",
          className,
        )}
      >
        {opcoes.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
      {ajuda && <span className="mt-1 block text-[12px] text-tenue">{ajuda}</span>}
    </label>
  );
}

/** Interruptor: usado para "sempre ligado" e companhia. */
export function Interruptor({
  ligado,
  aoTrocar,
  rotulo,
  descricao,
  desabilitado,
}: {
  ligado: boolean;
  aoTrocar: (v: boolean) => void;
  rotulo: string;
  descricao?: string;
  desabilitado?: boolean;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="min-w-0">
        <p className="text-[13px] font-medium text-tinta">{rotulo}</p>
        {descricao && <p className="text-[12.5px] text-fraco">{descricao}</p>}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={ligado}
        aria-label={rotulo}
        disabled={desabilitado}
        onClick={() => aoTrocar(!ligado)}
        className={juntar(
          "relative h-5 w-9 shrink-0 rounded-full transition-colors disabled:opacity-40",
          ligado ? "bg-contraste" : "bg-borda-forte",
        )}
      >
        <span
          className={juntar(
            "absolute top-0.5 size-4 rounded-full bg-superficie transition-[left]",
            ligado ? "left-[1.125rem]" : "left-0.5",
          )}
        />
      </button>
    </div>
  );
}

/** Aviso discreto: usado para "isso só vale no próximo start do container". */
export function Aviso({
  tom = "neutro",
  children,
}: {
  tom?: "neutro" | "atencao";
  children: ReactNode;
}) {
  return (
    <p
      className={juntar(
        "rounded-lg border px-3 py-2 text-[12.5px]",
        tom === "atencao"
          ? "border-espera/40 bg-elevada text-espera"
          : "border-borda bg-elevada text-fraco",
      )}
    >
      {children}
    </p>
  );
}

/** Marca de servidor de demonstração. */
export function Pastilha({ children }: { children: ReactNode }) {
  return (
    <span className="rounded-md border border-borda px-1.5 py-0.5 text-[10.5px] font-medium tracking-wide text-tenue uppercase">
      {children}
    </span>
  );
}
