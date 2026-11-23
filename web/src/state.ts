import { useCallback, useEffect, useRef, useState } from "react";
import { api, type AppState } from "./api";

type Connection = "connecting" | "live" | "down";

export function useAppState(enabled: boolean) {
  const [state, setState] = useState<AppState | null>(null);
  const [connection, setConnection] = useState<Connection>("connecting");
  const [expired, setExpired] = useState(false);
  const esRef = useRef<EventSource | null>(null);

  useEffect(() => {
    if (!enabled) return;
    if (import.meta.env.DEV && window.location.search.includes("data=")) {
      void import("./dev/worst").then(({ devAppState, devSet }) => {
        const set = devSet();
        if (!set) return;
        setState(devAppState(set));
        setConnection("live");
      });
      return;
    }

    const es = new EventSource("/api/stream");
    esRef.current = es;

    es.addEventListener("state", (e) => {
      try {
        setState(JSON.parse((e as MessageEvent).data));
        setConnection("live");
      } catch {
        
      }
    });

    es.onerror = async () => {
      setConnection("down");
      try {
        const { authenticated } = await api.me();
        if (!authenticated) setExpired(true);
      } catch {
        
      }
    };

    return () => {
      es.close();
      esRef.current = null;
    };
  }, [enabled]);

  useEffect(() => {
    if (!enabled || connection === "live") return;
    const t = setInterval(async () => {
      try {
        const [servers, system] = await Promise.all([
          api.servers(),
          api.system(),
        ]);
        setState({ servers, system, at: Math.floor(Date.now() / 1000) });
      } catch {
        
      }
    }, 5000);
    return () => clearInterval(t);
  }, [enabled, connection]);

  const reload = useCallback(async () => {
    const [servers, system] = await Promise.all([
      api.servers(),
      api.system(),
    ]);
    setState({ servers, system, at: Math.floor(Date.now() / 1000) });
  }, []);

  return { state, connection, expired, reload };
}

export function useClock(enabled = true) {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    const t = setInterval(() => setTick((n) => n + 1), 1000);
    return () => clearInterval(t);
  }, [enabled]);
}
