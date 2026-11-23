import type { Sessao } from "../api";
import { Vazio } from "./base";
import { dataHora, diaRelativo, duracao, hora } from "../formato";

/**
 * Lista de sessões em linhas que embrulham, não tabela: o Edu abre isso no
 * celular pelo Tailscale e tabela estoura a largura.
 */
export function LinhasSessao({
  sessoes,
  mostrarServidor = true,
  limite = 30,
}: {
  sessoes: Sessao[];
  mostrarServidor?: boolean;
  limite?: number;
}) {
  if (sessoes.length === 0) return <Vazio>Nenhuma sessão ainda.</Vazio>;

  const mostradas = sessoes.slice(0, limite);
  const resto = sessoes.length - mostradas.length;

  return (
    <>
    <ul className="divide-y divide-borda">
      {mostradas.map((s) => (
        <li
          key={s.id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-2.5 first:pt-0 last:pb-0"
        >
          <span className="text-[13px] font-medium text-tinta">
            {s.jogador}
          </span>
          {mostrarServidor && (
            <span className="text-[12px] text-tenue">{s.servidor}</span>
          )}
          <span className="ml-auto flex items-baseline gap-2.5 text-[12.5px] tabular-nums">
            <span className="text-fraco">
              {diaRelativo(s.entrou_em)} {hora(s.entrou_em)}
              {s.saiu_em ? ` → ${hora(s.saiu_em)}` : ""}
            </span>
            {s.aberta ? (
              <span className="inline-flex items-center gap-1.5 font-medium text-noar">
                <span className="size-1.5 rounded-full bg-noar" />
                {duracao(s.duracao_s)}
              </span>
            ) : (
              <span
                className="font-medium text-tinta"
                title={
                  s.fim_motivo
                    ? `saiu em ${dataHora(s.saiu_em ?? 0)} — ${s.fim_motivo}`
                    : undefined
                }
              >
                {duracao(s.duracao_s)}
              </span>
            )}
          </span>
        </li>
      ))}
    </ul>
    {resto > 0 && (
      <p className="pt-3 text-[12px] text-tenue">
        mais {resto} {resto === 1 ? "sessão" : "sessões"} no histórico
      </p>
    )}
    </>
  );
}
