import { useEffect, useState } from "react";
import { Copy, KeyRound, Plus, Trash2 } from "lucide-react";
import { api, type AppState, type Server } from "../api";
import {
  Notice,
  Button,
  TemplateField,
  Card,
  TextField,
  Label,
  Toggle,
  Badge,
  Select,
  PageTitle,
  Empty,
} from "../components/base";
import { dateTime, gb } from "../format";

export function Settings({
  state,
  reload,
}: {
  state: AppState | null;
  reload: () => void;
}) {
  if (!state) return <Empty>carregando…</Empty>;
  const { system, servers } = state;

  return (
    <>
      <PageTitle
        title="Configurações"
        subtitle="Tudo aqui é guardado no banco. Não existe arquivo de configuração para editar."
      />

      <div className="grid gap-4">
        <Card className="p-5">
          <Label>servidores</Label>
          {servers.length === 0 ? (
            <Empty>Nenhum servidor cadastrado.</Empty>
          ) : (
            <ul className="mt-3 divide-y divide-borda">
              {servers.map((s) => (
                <ServerRow key={s.id} s={s} onChanged={reload} />
              ))}
            </ul>
          )}
        </Card>

        <ChangePassword />
        <CurseForgeCard />
        <TokensCard />

        <Card className="p-5">
          <Label>esta máquina</Label>
          <dl className="mt-3 grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3">
            <TemplateField label="RAM total">
              {system.host_ram_total_mb > 0 ? gb(system.host_ram_total_mb) : "—"}
            </TemplateField>
            <TemplateField label="RAM livre">
              {system.host_ram_free_mb > 0 ? gb(system.host_ram_free_mb) : "—"}
            </TemplateField>
            <TemplateField label="docker">{system.docker_version || "—"}</TemplateField>
            <TemplateField label="RAM do controlador">
              {system.controller_rss_mb.toFixed(0)} MB
            </TemplateField>
            <TemplateField label="goroutines">{system.controller_goroutines}</TemplateField>
            <TemplateField label="sistema">{system.system}</TemplateField>
            <TemplateField label="pasta de dados">{system.data_dir}</TemplateField>
            <TemplateField label="rede docker">{system.docker_network}</TemplateField>
            <TemplateField label="versão">{system.version}</TemplateField>
          </dl>
        </Card>

        <Card className="p-5">
          <Label>precisa reiniciar o painel</Label>
          <p className="mt-2 text-[13px] leading-relaxed text-fraco">
            A porta do painel ({system.panel_port}) e a pasta de dados vêm da
            linha de comando, não do banco — mudar isso exige reiniciar o
            processo com <code className="font-mono">--port</code> ou{" "}
            <code className="font-mono">--data</code>. O painel não finge que
            aplicou algo que depende de reinício.
          </p>
          <p className="mt-2 text-[12.5px] text-tenue">
            Portas de jogo publicadas no host: {system.game_port_min}–
            {system.game_port_max}. Para usar outra, publique no{" "}
            <code className="font-mono">compose.yml</code> e suba de novo.
          </p>
        </Card>
      </div>
    </>
  );
}

function ServerRow({ s, onChanged }: { s: Server; onChanged: () => void }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="flex items-center gap-2 text-[13px] font-medium">
          {s.name}
          {s.demo && <Badge>demonstração</Badge>}
        </p>
        <p className="text-[12.5px] text-tenue">
          desliga vazio após {s.idle_minutes} min · carência{" "}
          {s.grace_minutes} min · {s.memory} ·{" "}
          {s.whitelist.length === 0
            ? "whitelist vazia"
            : `${s.whitelist.length} na whitelist`}
        </p>
      </div>
      <div className="w-full max-w-[14rem]">
        <Toggle
          label="Sempre ligado"
          on={s.always_on}
          disabled={s.demo}
          onChange={async (v) => {
            await api.updateServer(s.id, { always_on: v });
            onChanged();
          }}
        />
      </div>
    </li>
  );
}

function ChangePassword() {
  const [currentPwd, setCurrentPwd] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [error, setError] = useState("");
  const [ok, setOk] = useState(false);
  const [sending, setSending] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setOk(false);
    if (next !== repeat) {
      setError("as duas senhas novas não são iguais");
      return;
    }
    setSending(true);
    try {
      await api.changePassword(currentPwd, next);
      setOk(true);
      setCurrentPwd("");
      setNext("");
      setRepeat("");
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSending(false);
    }
  }

  return (
    <Card className="p-5">
      <Label>senha do painel</Label>
      <form onSubmit={submit} className="mt-4 grid gap-4 sm:grid-cols-3">
        <TextField
          label="senha atual"
          type="password"
          autoComplete="current-password"
          value={currentPwd}
          onChange={(e) => setCurrentPwd(e.target.value)}
        />
        <TextField
          label="senha nova"
          type="password"
          autoComplete="new-password"
          value={next}
          onChange={(e) => setNext(e.target.value)}
        />
        <TextField
          label="repita a nova"
          type="password"
          autoComplete="new-password"
          value={repeat}
          onChange={(e) => setRepeat(e.target.value)}
        />
        <div className="sm:col-span-3 flex items-center gap-3">
          <Button
            type="submit"
            variant="primary"
            loading={sending}
            disabled={!currentPwd || !next}
          >
            Trocar senha
          </Button>
          {ok && (
            <span className="text-[12.5px] text-noar">
              trocada — as outras sessões foram derrubadas
            </span>
          )}
        </div>
      </form>
      {error && <p className="mt-3 text-[12.5px] text-alerta">{error}</p>}
    </Card>
  );
}

interface TokenView {
  id: number;
  name: string;
  prefix: string;
  scope: string;
  created_at: number;
  used_at: number | null;
  revoked: boolean;
}

const scopeHelp: Record<string, string> = {
  read: "só ver estado, jogadores e logs",
  operate: "ver + ligar, desligar e reiniciar",
  admin: "tudo, inclusive criar e remover servidor",
};

function TokensCard() {
  const [tokens, setTokens] = useState<TokenView[] | null>(null);
  const [scopes, setScopes] = useState<string[]>(["read", "operate", "admin"]);
  const [name, setName] = useState("");
  const [scope, setScope] = useState("read");
  const [freshToken, setFreshToken] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);

  async function load() {
    try {
      const r = await fetch("/api/tokens").then((x) => x.json());
      setTokens(r.tokens ?? []);
      if (r.scopes) setScopes(r.scopes);
    } catch {
      setTokens([]);
    }
  }

  useEffect(() => {
    load();
  }, []);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setCreating(true);
    setError("");
    setFreshToken(null);
    try {
      const r = await fetch("/api/tokens", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name, scope }),
      });
      const bodyOf = await r.json();
      if (!r.ok) throw new Error(bodyOf?.error ?? `HTTP ${r.status}`);
      setFreshToken(bodyOf.value);
      setName("");
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setCreating(false);
    }
  }

  return (
    <Card className="p-5">
      <Label>tokens de acesso</Label>
      <p className="mt-2 text-[12.5px] leading-relaxed text-fraco">
        Para o que não é navegador: scripts, o cliente de um amigo, e o
        servidor MCP que vem na fase 2. Use no cabeçalho{" "}
        <code className="font-mono">Authorization: Bearer …</code>. O painel
        guarda só o hash.
      </p>

      {freshToken && (
        <div className="mt-4 rounded-lg border border-borda bg-elevada p-3">
          <p className="text-[12px] font-medium text-tinta">
            Token criado — copie agora, ele não aparece de novo:
          </p>
          <div className="mt-2 flex items-center gap-2">
            <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fraco">
              {freshToken}
            </code>
            <Button
              icon={<Copy size={13} strokeWidth={1.9} />}
              className="h-7 px-2 text-[12px]"
              onClick={() => navigator.clipboard?.writeText(freshToken)}
            >
              copiar
            </Button>
          </div>
        </div>
      )}

      <form onSubmit={create} className="mt-4 grid gap-3 sm:grid-cols-[1fr_auto_auto] sm:items-end">
        <TextField
          label="nome do token"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="mcp do claude code"
        />
        <Select
          label="escopo"
          options={scopes}
          value={scope}
          onChange={(e) => setScope(e.target.value)}
          help={scopeHelp[scope]}
        />
        <Button
          type="submit"
          variant="primary"
          icon={<Plus size={14} strokeWidth={2} />}
          loading={creating}
          disabled={!name}
        >
          Criar
        </Button>
      </form>
      {error && <p className="mt-2 text-[12.5px] text-alerta">{error}</p>}

      {tokens && tokens.length > 0 && (
        <ul className="mt-5 divide-y divide-borda border-t border-borda pt-1">
          {tokens.map((t) => (
            <li
              key={t.id}
              className="flex flex-wrap items-center justify-between gap-3 py-2.5"
            >
              <div className="min-w-0">
                <p className="flex items-center gap-2 text-[13px] font-medium">
                  <KeyRound size={13} strokeWidth={1.9} className="text-tenue" />
                  {t.name}
                  {t.revoked && <Badge>revogado</Badge>}
                </p>
                <p className="text-[12px] text-tenue">
                  <code className="font-mono">{t.prefix}…</code> · {t.scope} ·
                  criado {dateTime(t.created_at)}
                  {t.used_at ? ` · usado ${dateTime(t.used_at)}` : " · nunca usado"}
                </p>
              </div>
              {!t.revoked && (
                <Button
                  icon={<Trash2 size={13} strokeWidth={1.9} />}
                  className="h-7 px-2 text-[12px]"
                  onClick={async () => {
                    await fetch(`/api/tokens/${t.id}`, { method: "DELETE" });
                    load();
                  }}
                >
                  revogar
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}

      {tokens?.length === 0 && (
        <div className="mt-4">
          <Notice>Nenhum token criado ainda.</Notice>
        </div>
      )}
    </Card>
  );
}

function CurseForgeCard() {
  const [configured, setConfigured] = useState(false);
  const [key, setKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  async function refresh() {
    try {
      const r = await api.curseForge();
      setConfigured(r.configured);
    } catch {
      setConfigured(false);
    }
  }

  useEffect(() => {
    refresh();
  }, []);

  async function save(remove: boolean) {
    setSaving(true);
    setError("");
    setSaved(false);
    try {
      const r = await api.setCurseForgeKey(remove ? "" : key);
      setConfigured(r.configured);
      setKey("");
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="p-5">
      <Label>chave do CurseForge</Label>
      <p className="mt-2 text-[12.5px] leading-relaxed text-fraco">
        O Modrinth é aberto e já funciona. O CurseForge exige uma chave de API
        por instalação — pegue a sua em{" "}
        <code className="font-mono">console.curseforge.com</code> e cole aqui.
        O painel guarda a chave no banco e passa para o container; ela nunca
        volta para a tela.
      </p>
      <p className="mt-2 text-[12.5px] text-fraco">
        Situação:{" "}
        {configured ? (
          <strong className="text-noar">chave definida</strong>
        ) : (
          <strong className="text-tenue">sem chave — só Modrinth</strong>
        )}
      </p>
      <div className="mt-3 flex flex-wrap items-end gap-2">
        <div className="min-w-[18rem] flex-1">
          <TextField
            label="chave de API"
            type="password"
            value={key}
            onChange={(e) => setKey(e.target.value)}
            placeholder="$2a$10$..."
          />
        </div>
        <Button variant="primary" loading={saving} disabled={!key} onClick={() => save(false)}>
          Salvar
        </Button>
        {configured && (
          <Button loading={saving} onClick={() => save(true)}>
            Tirar
          </Button>
        )}
      </div>
      {saved && <p className="mt-2 text-[12.5px] text-noar">guardada</p>}
      {error && <p className="mt-2 text-[12.5px] text-alerta">{error}</p>}
      <p className="mt-3 text-[12px] text-tenue">
        Mod do CurseForge não entra no pack .mrpack do cliente: a licença deles
        não deixa redistribuir o arquivo por link.
      </p>
    </Card>
  );
}
