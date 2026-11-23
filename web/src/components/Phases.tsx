import type { PhaseStep, Server } from "../api";
import { duration } from "../format";

const labels: Record<string, string> = {
  preparing: "preparando o servidor",
  downloading: "baixando mods e arquivos",
  world: "carregando o mundo",
  ready: "pronto para entrar",
};

const order = ["preparing", "downloading", "world", "ready"];

export function Phases({ s }: { s: Server }) {
  const steps = s.phases ?? [];
  if (steps.length === 0) return null;

  const now = Math.floor(Date.now() / 1000);
  const last = steps[steps.length - 1];
  const done = last.phase === "ready";
  const next = done ? null : nextLabel(last.phase);

  return (
    <ol className="space-y-2">
      {steps.map((step, i) => {
        const end = i + 1 < steps.length ? steps[i + 1].at : now;
        const current = i === steps.length - 1 && !done;
        return (
          <li
            key={`${step.phase}-${step.at}`}
            className="entrando flex items-center gap-2.5"
          >
            <Dot current={current} />
            <span
              className={
                current ? "text-sm text-tinta" : "text-sm text-fraco"
              }
            >
              {labels[step.phase] ?? step.phase}
            </span>
            {current && <Percent step={step} />}
            <span className="ml-auto shrink-0 text-meta text-tenue tabular-nums">
              {duration(Math.max(0, end - step.at))}
            </span>
          </li>
        );
      })}
      {next && (
        <li className="flex items-center gap-2.5">
          <span className="size-1.5 shrink-0 rounded-full border border-borda-forte" />
          <span className="text-sm text-tenue">{next}</span>
        </li>
      )}
    </ol>
  );
}

function nextLabel(current: string): string {
  const i = order.indexOf(current);
  if (i < 0) return labels.ready;
  return labels[order[i + 1] ?? "ready"] ?? labels.ready;
}

function Dot({ current }: { current: boolean }) {
  return (
    <span
      className={[
        "size-1.5 shrink-0 rounded-full",
        current ? "bg-espera pulsando" : "bg-noar",
      ].join(" ")}
    />
  );
}

function Percent({ step }: { step: PhaseStep }) {
  if (!step.percent) return null;
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="h-1 w-16 overflow-hidden rounded-full bg-borda">
        <span
          className="block h-full origin-left rounded-full bg-fraco transition-transform duration-500 ease-[var(--ease-out)]"
          style={{ transform: `scaleX(${step.percent / 100})` }}
        />
      </span>
      <span className="text-meta text-tenue tabular-nums">{step.percent}%</span>
    </span>
  );
}
