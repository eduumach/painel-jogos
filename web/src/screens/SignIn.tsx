import { useState } from "react";
import { api, type Me } from "../api";
import { Notice, Button, ErrorText } from "../components/base";

const steps = [
  { title: "Escolher a senha do painel", hint: "é ela que protege os seus servidores" },
  { title: "Criar o primeiro servidor", hint: "escolhendo o jogo e a RAM, sem editar arquivo" },
  { title: "Dizer quem pode jogar", hint: "só quem está na lista acorda e entra" },
];

export function SignIn({ me, onSignedIn }: { me: Me; onSignedIn: () => void }) {
  const firstRun = !me.configured;
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [error, setError] = useState("");
  const [sending, setSending] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    if (firstRun && password !== repeat) {
      setError("as duas senhas não são iguais");
      return;
    }
    setSending(true);
    try {
      if (firstRun) await api.setup(password);
      else await api.signIn(password);
      onSignedIn();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSending(false);
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-fundo px-5 py-10">
      <div className="w-full max-w-[26rem]">
        <h1 className="text-title font-semibold">painel de jogos</h1>
        <p className="mt-1.5 text-sm leading-relaxed text-fraco">
          {firstRun
            ? "Primeira vez aqui. São três passos até alguém entrar no servidor."
            : "Entre com a senha do painel."}
        </p>

        {firstRun && (
          <ol className="mt-6 space-y-3">
            {steps.map((s, i) => (
              <li key={s.title} className="flex gap-3">
                <span
                  className={[
                    "mt-px flex size-6 shrink-0 items-center justify-center rounded-full text-meta font-medium tabular-nums",
                    i === 0
                      ? "bg-contraste text-contraste-tinta"
                      : "border border-borda text-tenue",
                  ].join(" ")}
                >
                  {i + 1}
                </span>
                <div className="min-w-0">
                  <p
                    className={
                      i === 0 ? "text-sm font-medium text-tinta" : "text-sm text-fraco"
                    }
                  >
                    {s.title}
                  </p>
                  <p className="text-meta text-tenue">{s.hint}</p>
                </div>
              </li>
            ))}
          </ol>
        )}

        <form
          onSubmit={submit}
          className="mt-6 rounded-card border border-borda bg-superficie p-5 shadow-card"
        >
          {firstRun && !me.can_setup && (
            <div className="mb-5">
              <Notice tone="warning">
                Você está acessando de fora da rede local. Por segurança, a
                senha do painel só pode ser definida pela rede de casa, pelo
                Tailscale ou na própria máquina.
              </Notice>
            </div>
          )}

          <div className="space-y-4">
            <label className="block">
              <span className="text-micro font-medium tracking-wide text-tenue uppercase">
                {firstRun ? "senha nova" : "senha"}
              </span>
              <input
                type="password"
                value={password}
                autoFocus
                autoComplete={firstRun ? "new-password" : "current-password"}
                onChange={(e) => setPassword(e.target.value)}
                className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-base text-tinta transition-colors hover:border-borda-forte placeholder:text-tenue"
                placeholder="••••••••"
              />
              {firstRun && (
                <span className="mt-1 block text-meta text-tenue">
                  Pelo menos 8 caracteres. Fica guardada embaralhada (hash
                  bcrypt), nunca em texto puro.
                </span>
              )}
            </label>

            {firstRun && (
              <label className="block">
                <span className="text-micro font-medium tracking-wide text-tenue uppercase">
                  repita a senha
                </span>
                <input
                  type="password"
                  value={repeat}
                  autoComplete="new-password"
                  onChange={(e) => setRepeat(e.target.value)}
                  className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-base text-tinta transition-colors hover:border-borda-forte placeholder:text-tenue"
                  placeholder="••••••••"
                />
              </label>
            )}
          </div>

          {error && (
            <div className="mt-3">
              <ErrorText>{error}</ErrorText>
            </div>
          )}

          <Button
            type="submit"
            variant="primary"
            loading={sending}
            disabled={firstRun && !me.can_setup}
            className="mt-5 w-full"
          >
            {firstRun ? "Definir senha e entrar" : "Entrar"}
          </Button>
        </form>

        <p className="mt-6 text-center text-micro text-tenue">
          painel-jogos {me.version}
        </p>
      </div>
    </div>
  );
}
