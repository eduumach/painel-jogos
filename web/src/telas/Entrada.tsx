import { useState } from "react";
import { api, type Eu } from "../api";
import { Aviso, Botao } from "../componentes/base";

/**
 * Entrada cuida das duas telas iniciais:
 *  - primeira execução: define a senha do painel (não existe arquivo de
 *    config, nem senha para copiar de log);
 *  - depois: pede a senha.
 */
export function Entrada({ eu, aoEntrar }: { eu: Eu; aoEntrar: () => void }) {
  const primeiraVez = !eu.configurado;
  const [senha, setSenha] = useState("");
  const [repetir, setRepetir] = useState("");
  const [erro, setErro] = useState("");
  const [enviando, setEnviando] = useState(false);

  async function enviar(e: React.FormEvent) {
    e.preventDefault();
    setErro("");
    if (primeiraVez && senha !== repetir) {
      setErro("as duas senhas não são iguais");
      return;
    }
    setEnviando(true);
    try {
      if (primeiraVez) await api.configurar(senha);
      else await api.entrar(senha);
      aoEntrar();
    } catch (err) {
      setErro(err instanceof Error ? err.message : String(err));
    } finally {
      setEnviando(false);
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-fundo px-5 py-10">
      <form onSubmit={enviar} className="w-full max-w-[340px]">
        <h1 className="text-[19px] font-semibold tracking-[-0.01em]">
          painel de jogos
        </h1>
        <p className="mt-1 mb-7 text-[13px] leading-relaxed text-fraco">
          {primeiraVez
            ? "Primeira vez aqui. Escolha a senha do painel — é ela que protege os seus servidores."
            : "O painel controla containers. Entre com a senha."}
        </p>

        {primeiraVez && !eu.pode_configurar && (
          <div className="mb-5">
            <Aviso tom="atencao">
              Você está acessando de fora da rede local. Por segurança, a senha
              do painel só pode ser definida pela LAN, pelo Tailscale ou na
              própria máquina.
            </Aviso>
          </div>
        )}

        <div className="space-y-4">
          <label className="block">
            <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
              {primeiraVez ? "senha nova" : "senha"}
            </span>
            <input
              type="password"
              value={senha}
              autoFocus
              autoComplete={primeiraVez ? "new-password" : "current-password"}
              onChange={(e) => setSenha(e.target.value)}
              className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-[14px] text-tinta placeholder:text-tenue"
              placeholder="••••••••"
            />
            {primeiraVez && (
              <span className="mt-1 block text-[12px] text-tenue">
                Pelo menos 8 caracteres. Fica guardada como hash bcrypt.
              </span>
            )}
          </label>

          {primeiraVez && (
            <label className="block">
              <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
                repita a senha
              </span>
              <input
                type="password"
                value={repetir}
                autoComplete="new-password"
                onChange={(e) => setRepetir(e.target.value)}
                className="mt-1.5 h-10 w-full rounded-lg border border-borda bg-superficie px-3 text-[14px] text-tinta placeholder:text-tenue"
                placeholder="••••••••"
              />
            </label>
          )}
        </div>

        {erro && <p className="mt-3 text-[12.5px] text-alerta">{erro}</p>}

        <Botao
          type="submit"
          variacao="primario"
          carregando={enviando}
          disabled={primeiraVez && !eu.pode_configurar}
          className="mt-5 w-full"
        >
          {primeiraVez ? "Definir senha e entrar" : "Entrar"}
        </Botao>

        <p className="mt-6 text-center text-[11.5px] text-tenue">
          painel-jogos {eu.versao}
        </p>
      </form>
    </div>
  );
}
