import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, Route, Routes } from "react-router-dom";
import { api, type Eu } from "./api";
import { useEstado, useRelogio } from "./estado";
import { Layout } from "./componentes/Layout";
import { Entrada } from "./telas/Entrada";
import { Inicio } from "./telas/Inicio";
import { NovoServidor } from "./telas/NovoServidor";
import { TelaServidor } from "./telas/Servidor";
import { Jogadores } from "./telas/Jogadores";
import { Atividade } from "./telas/Atividade";
import { Configuracoes } from "./telas/Configuracoes";
import { Vazio } from "./componentes/base";

export function App() {
  const [eu, setEu] = useState<Eu | null>(null);

  const conferir = useCallback(async () => {
    try {
      setEu(await api.eu());
    } catch {
      setEu({ configurado: false, autenticado: false, pode_configurar: false, versao: "?" });
    }
  }, []);

  useEffect(() => {
    conferir();
  }, [conferir]);

  const dentro = eu?.autenticado === true;
  const { estado, conexao, expirou, recarregar } = useEstado(dentro);
  // Faz o uptime e o "vazio há" andarem entre eventos do SSE.
  useRelogio(dentro);

  useEffect(() => {
    if (expirou) conferir();
  }, [expirou, conferir]);

  if (!eu) return <div className="min-h-dvh bg-fundo" />;
  if (!dentro) return <Entrada eu={eu} aoEntrar={conferir} />;

  return (
    <BrowserRouter>
      <Routes>
        <Route
          element={
            <Layout
              sistema={estado?.sistema}
              conexao={conexao}
              aoSair={conferir}
            />
          }
        >
          <Route index element={<Inicio estado={estado} recarregar={recarregar} />} />
          <Route path="novo" element={<NovoServidor />} />
          <Route
            path="servidor/:id"
            element={<TelaServidor estado={estado} recarregar={recarregar} />}
          />
          <Route path="jogadores" element={<Jogadores />} />
          <Route path="atividade" element={<Atividade />} />
          <Route
            path="configuracoes"
            element={<Configuracoes estado={estado} recarregar={recarregar} />}
          />
          <Route path="*" element={<Vazio>Página não encontrada.</Vazio>} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
