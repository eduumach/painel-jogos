import type { Event } from "../api";
import { Avatar } from "./Avatar";
import { Empty } from "./base";
import { relativeDay, timeOf } from "../format";

export const eventText: Record<string, string> = {
  started: "ligou",
  stopped: "desligou",
  restarted: "reiniciou",
  recreated: "servidor recriado — o mundo ficou",
  ready: "ficou pronto para entrar",
  joined: "entrou",
  left: "saiu",
  created: "criado no painel",
  removed: "removido do painel",
  edited: "configuração mudada",
  imported: "importado",
  container_created: "preparado pela primeira vez",
  wake_on_connect: "acordou porque alguém tentou entrar",
  login_refused: "entrada recusada: fora da lista de quem pode jogar",
  always_on: "marcado como sempre ligado",
  sessions_closed: "sessões encerradas",
  reconciled: "estado reconciliado com o docker",
  panel_configured: "painel configurado",
  password_changed: "senha trocada",
  token_created: "chave de acesso criada",
  token_revoked: "chave de acesso revogada",
  login_blocked: "endereço bloqueado por errar a senha várias vezes",
  local_only: "modo “só rede local” mudado",
  mods_applied: "lista de mods aplicada",
  mod_added: "mod escolhido",
  mod_removed: "mod tirado da lista",
  modpack_set: "modpack escolhido",
  mods_version_type: "aceitação de versões beta mudada",
  pack_link: "link do pack criado",
  curseforge_key: "chave do CurseForge mudada",
  mods_failed: "a aplicação de mods falhou",
  crashed: "o servidor caiu sozinho",
  warning: "aviso",
  error: "erro",
};

const playerEvents = new Set(["joined", "left"]);

const toneOf: Record<string, string> = {
  login_blocked: "bg-espera",
  local_only: "bg-espera",
  mods_failed: "bg-alerta",
  crashed: "bg-alerta",
  error: "bg-alerta",
  warning: "bg-espera",
  login_refused: "bg-espera",
  joined: "bg-noar",
  ready: "bg-noar",
  started: "bg-noar",
};

export function Timeline({
  events,
  showServer = false,
  limit = 40,
}: {
  events: Event[];
  showServer?: boolean;
  limit?: number;
}) {
  if (events.length === 0) {
    return (
      <Empty hint="Ligar, entrar, sair, desligar: tudo que acontecer aqui vira uma linha.">
        Nada aconteceu ainda.
      </Empty>
    );
  }

  const shown = events.slice(0, limit);
  const rest = events.length - shown.length;
  let lastDay = "";

  return (
    <>
      <ol className="space-y-0.5">
        {shown.map((e) => {
          const day = relativeDay(e.created_at);
          const newDay = day !== lastDay;
          lastDay = day;
          const player = playerEvents.has(e.kind) ? e.detail : "";
          return (
            <li key={e.id}>
              {newDay && (
                <p className="mt-3 mb-1.5 text-micro font-medium tracking-wide text-tenue uppercase first:mt-0">
                  {day}
                </p>
              )}
              <div className="flex items-baseline gap-2.5 py-1">
                <time
                  dateTime={new Date(e.created_at * 1000).toISOString()}
                  className="w-10 shrink-0 text-meta text-tenue tabular-nums"
                >
                  {timeOf(e.created_at)}
                </time>
                <span
                  className={[
                    "mt-[0.4rem] size-1.5 shrink-0 rounded-full",
                    toneOf[e.kind] ?? "bg-borda-forte",
                  ].join(" ")}
                />
                <div className="min-w-0 flex-1">
                  <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
                    {player && (
                      <span className="inline-flex min-w-0 max-w-[14rem] items-center gap-1.5">
                        <Avatar nick={player} size={18} />
                        <span className="truncate font-medium">{player}</span>
                      </span>
                    )}
                    <span className={player ? "text-fraco" : "text-tinta"}>
                      {eventText[e.kind] ?? e.kind}
                    </span>
                    {showServer && e.server && (
                      <span className="min-w-0 max-w-[14rem] truncate text-meta text-tenue">
                        {e.server}
                      </span>
                    )}
                  </p>
                  {e.detail && !player && (
                    <p className="text-meta text-tenue [overflow-wrap:anywhere]">
                      {e.detail}
                    </p>
                  )}
                </div>
              </div>
            </li>
          );
        })}
      </ol>
      {rest > 0 && (
        <p className="pt-3 text-meta text-tenue">
          mais {rest} {rest === 1 ? "linha" : "linhas"} no histórico
        </p>
      )}
    </>
  );
}
