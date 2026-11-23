import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, Route, Routes } from "react-router-dom";
import { api, type Me } from "./api";
import { useAppState, useClock } from "./state";
import { Layout } from "./components/Layout";
import { SignIn } from "./screens/SignIn";
import { Home } from "./screens/Home";
import { NewServer } from "./screens/NewServer";
import { ServerDetail } from "./screens/ServerDetail";
import { Players } from "./screens/Players";
import { Activity } from "./screens/Activity";
import { Settings } from "./screens/Settings";
import { Empty } from "./components/base";
import { DevDataSwitch } from "./dev/Switch";
import { devSet } from "./dev/worst";

export function App() {
  const [me, setEu] = useState<Me | null>(null);

  const refreshMe = useCallback(async () => {
    try {
      setEu(await api.me());
    } catch {
      setEu({ configured: false, authenticated: false, can_setup: false, version: "?" });
    }
  }, []);

  useEffect(() => {
    refreshMe();
  }, [refreshMe]);

  const signedIn = me?.authenticated === true;
  const { state, connection, expired, reload } = useAppState(signedIn);
  useClock(signedIn);

  useEffect(() => {
    if (expired) refreshMe();
  }, [expired, refreshMe]);

  if (!me) return <div className="min-h-dvh bg-fundo" />;
  if (!signedIn) return <SignIn me={me} onSignedIn={refreshMe} />;

  return (
    <BrowserRouter>
      {import.meta.env.DEV && devSet() && <DevDataSwitch />}
      <Routes>
        <Route
          element={
            <Layout
              system={state?.system}
              servers={state?.servers}
              connection={connection}
              exposed={me.from_internet === true}
              onSignOut={refreshMe}
            />
          }
        >
          <Route index element={<Home state={state} reload={reload} />} />
          <Route path="new" element={<NewServer />} />
          <Route
            path="server/:id"
            element={<ServerDetail state={state} reload={reload} />}
          />
          <Route path="players" element={<Players />} />
          <Route path="activity" element={<Activity />} />
          <Route
            path="settings"
            element={<Settings state={state} reload={reload} />}
          />
          <Route path="*" element={<Empty>Página não encontrada.</Empty>} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
