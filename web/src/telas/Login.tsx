import { useState } from "react";
import { api } from "../api";
import { Botao } from "../componentes/base";

export function Login({ aoEntrar }: { aoEntrar: () => void }) {
  const [senha, setSenha] = useState("");
  const [erro, setErro] = useState("");
  const [enviando, setEnviando] = useState(false);

  async function enviar(e: React.FormEvent) {
    e.preventDefault();
    setEnviando(true);
    setErro("");
    try {
      await api.entrar(senha);
      aoEntrar();
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setEnviando(false);
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-fundo px-5">
      <form onSubmit={enviar} className="w-full max-w-[320px]">
        <h1 className="text-[19px] font-semibold tracking-[-0.01em]">
          painel de jogos
        </h1>
        <p className="mt-1 mb-7 text-[13px] text-fraco">
          O painel controla containers. Entre com a senha.
        </p>

        <label className="block">
          <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
            senha
          </span>
          <input
            type="password"
            value={senha}
            autoFocus
            autoComplete="current-password"
            onChange={(e) => setSenha(e.target.value)}
            className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-[14px] text-tinta placeholder:text-tenue"
            placeholder="••••••••"
          />
        </label>

        {erro && <p className="mt-3 text-[12.5px] text-alerta">{erro}</p>}

        <Botao
          type="submit"
          variacao="primario"
          carregando={enviando}
          className="mt-5 w-full"
        >
          Entrar
        </Botao>
      </form>
    </div>
  );
}
