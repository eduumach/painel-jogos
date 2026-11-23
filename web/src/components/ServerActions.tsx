import { useEffect, useState } from "react";
import { Play, RotateCcw, Square } from "../icons";
import { api, type Server } from "../api";
import { Button, ErrorText } from "./base";
import { Phases } from "./Phases";

export function ServerActions({
  s,
  onChanged,
  className = "",
  compact = false,
  stretch = false,
  phases = false,
}: {
  s: Server;
  onChanged: () => void;
  className?: string;
  compact?: boolean;
  stretch?: boolean;
  phases?: boolean;
}) {
  const [busy, setBusy] = useState<string | null>(null);
  const [armed, setArmed] = useState(false);
  const [error, setError] = useState("");
  const busyNow = s.action !== "" || busy !== null;
  const inside = s.players.length;

  useEffect(() => {
    if (!armed) return;
    const t = setTimeout(() => setArmed(false), 6000);
    return () => clearTimeout(t);
  }, [armed]);

  async function run(action: "start" | "stop" | "restart") {
    setBusy(action);
    setArmed(false);
    setError("");
    try {
      await api.action(s.id, action);
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(null);
    }
  }

  const stopped = s.state === "stopped";
  const stretchClass = stretch ? "w-full rounded-full" : "";

  return (
    <div className={className}>
      <div className="flex flex-wrap items-center gap-2">
        {stopped ? (
          <Button
            variant="primary"
            className={stretchClass}
            icon={<Play size={14} strokeWidth={2} />}
            loading={
              busy === "start" ||
              s.action === "starting" ||
              s.action === "preparing" ||
              s.action === "applying"
            }
            disabled={busyNow || s.demo}
            onClick={() => run("start")}
          >
            Ligar
          </Button>
        ) : (
          <>
            <Button
              className={stretchClass}
              icon={<Square size={13} strokeWidth={2} />}
              loading={busy === "stop" || s.action === "stopping"}
              disabled={busyNow || s.demo}
              onClick={() => (inside > 0 && !armed ? setArmed(true) : run("stop"))}
            >
              {inside > 0 && armed
                ? `Confirmar: ${inside} ${inside === 1 ? "pessoa" : "pessoas"} dentro`
                : "Desligar"}
            </Button>
            {!compact && (
              <Button
                icon={<RotateCcw size={14} strokeWidth={1.9} />}
                loading={busy === "restart" || s.action === "restarting"}
                disabled={busyNow || s.demo}
                onClick={() => run("restart")}
              >
                Reiniciar
              </Button>
            )}
          </>
        )}
      </div>

      {inside > 0 && armed && (
        <p role="status" className="mt-2 text-meta text-espera">
          Tem gente jogando agora. Clique de novo para desligar mesmo assim — o
          mundo é salvo antes.
        </p>
      )}

      {phases && s.state === "starting" && (s.phases?.length ?? 0) > 0 && (
        <div className="mt-4 max-w-[26rem]">
          <Phases s={s} />
        </div>
      )}

      {error && (
        <div className="mt-2">
          <ErrorText>{error}</ErrorText>
        </div>
      )}
    </div>
  );
}
