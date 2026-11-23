import { useCallback, useEffect, useRef, useState } from "react";
import { api, type Estado } from "./api";

type Conexao = "conectando" | "ao-vivo" | "caiu";

/**
 * useEstado assina o SSE do controlador. A tela nunca deve mentir sobre o
 * estado do servidor, então: o estado inteiro vem pronto do servidor a cada
 * mudança (mais um batimento de 10s), e se o SSE cair caímos para polling.
 */
export function useEstado(ativo: boolean) {
  const [estado, setEstado] = useState<Estado | null>(null);
  const [conexao, setConexao] = useState<Conexao>("conectando");
  const [expirou, setExpirou] = useState(false);
  const esRef = useRef<EventSource | null>(null);

  useEffect(() => {
    if (!ativo) return;

    const es = new EventSource("/api/stream");
    esRef.current = es;

    es.addEventListener("estado", (e) => {
      try {
        setEstado(JSON.parse((e as MessageEvent).data));
        setConexao("ao-vivo");
      } catch {
        /* payload truncado: o próximo evento corrige */
      }
    });

    es.onerror = async () => {
      setConexao("caiu");
      // Erro repetido no SSE normalmente é sessão expirada: confirmamos.
      try {
        const { autenticado } = await api.eu();
        if (!autenticado) setExpirou(true);
      } catch {
        /* controlador fora do ar: o EventSource reconecta sozinho */
      }
    };

    return () => {
      es.close();
      esRef.current = null;
    };
  }, [ativo]);

  // Rede de segurança: se o SSE não está entregando, busca na mão.
  useEffect(() => {
    if (!ativo || conexao === "ao-vivo") return;
    const t = setInterval(async () => {
      try {
        const [servidores, sistema] = await Promise.all([
          api.servidores(),
          api.sistema(),
        ]);
        setEstado({ servidores, sistema, em: Math.floor(Date.now() / 1000) });
      } catch {
        /* ignora: já estamos mostrando "sem conexão" */
      }
    }, 5000);
    return () => clearInterval(t);
  }, [ativo, conexao]);

  const recarregar = useCallback(async () => {
    const [servidores, sistema] = await Promise.all([
      api.servidores(),
      api.sistema(),
    ]);
    setEstado({ servidores, sistema, em: Math.floor(Date.now() / 1000) });
  }, []);

  return { estado, conexao, expirou, recarregar };
}

/** useRelogio devolve um contador que anda de segundo em segundo, para o
 *  uptime na tela não ficar congelado entre eventos. */
export function useRelogio(ativo = true) {
  const [, setTique] = useState(0);
  useEffect(() => {
    if (!ativo) return;
    const t = setInterval(() => setTique((n) => n + 1), 1000);
    return () => clearInterval(t);
  }, [ativo]);
}
