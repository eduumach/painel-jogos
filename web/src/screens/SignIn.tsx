import { useState } from "react";
import { api, type Me } from "../api";
import { Notice, Button } from "../components/base";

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
      <form onSubmit={submit} className="w-full max-w-[340px]">
        <h1 className="text-[19px] font-semibold tracking-[-0.01em]">
          painel de jogos
        </h1>
        <p className="mt-1 mb-7 text-[13px] leading-relaxed text-fraco">
          {firstRun
            ? "Primeira vez aqui. Escolha a senha do painel — é ela que protege os seus servidores."
            : "O painel controla containers. Entre com a senha."}
        </p>

        {firstRun && !me.can_setup && (
          <div className="mb-5">
            <Notice tone="warning">
              Você está acessando de fora da rede local. Por segurança, a senha
              do painel só pode ser definida pela LAN, pelo Tailscale ou na
              própria máquina.
            </Notice>
          </div>
        )}

        <div className="space-y-4">
          <label className="block">
            <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
              {firstRun ? "senha nova" : "senha"}
            </span>
            <input
              type="password"
              value={password}
              autoFocus
              autoComplete={firstRun ? "new-password" : "current-password"}
              onChange={(e) => setPassword(e.target.value)}
              className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-[14px] text-tinta placeholder:text-tenue"
              placeholder="••••••••"
            />
            {firstRun && (
              <span className="mt-1 block text-[12px] text-tenue">
                Pelo menos 8 caracteres. Fica guardada como hash bcrypt.
              </span>
            )}
          </label>

          {firstRun && (
            <label className="block">
              <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
                repita a password
              </span>
              <input
                type="password"
                value={repeat}
                autoComplete="new-password"
                onChange={(e) => setRepeat(e.target.value)}
                className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-[14px] text-tinta placeholder:text-tenue"
                placeholder="••••••••"
              />
            </label>
          )}
        </div>

        {error && <p className="mt-3 text-[12.5px] text-alerta">{error}</p>}

        <Button
          type="submit"
          variant="primary"
          loading={sending}
          disabled={firstRun && !me.can_setup}
          className="mt-5 w-full"
        >
          {firstRun ? "Definir senha e entrar" : "Entrar"}
        </Button>

        <p className="mt-6 text-center text-[11.5px] text-tenue">
          painel-jogos {me.version}
        </p>
      </form>
    </div>
  );
}
