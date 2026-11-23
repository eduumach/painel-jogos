import { useEffect, useState } from "react";
import { Copy, KeyRound, Plus, Trash2 } from "../icons";
import { api, type AppState, type Security, type Server } from "../api";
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
  ListSkeleton,
  ErrorText,
} from "../components/base";
import { dateTime, gb } from "../format";
import { currentUi, setUi } from "../variant";
import { currentTema, setTema, type Tema } from "../tema";
import { LogOut } from "../icons";

export function Settings({
  state,
  reload,
}: {
  state: AppState | null;
  reload: () => void;
}) {
  if (!state) {
    return (
      <>
        <PageTitle title="Configurações" />
        <div className="grid gap-4">
          <Card className="p-5">
            <ListSkeleton rows={3} />
          </Card>
          <Card className="p-5">
            <ListSkeleton rows={3} />
          </Card>
        </div>
      </>
    );
  }
  const { system, servers } = state;

  return (
    <>
      <PageTitle
        title="Ajustes"
        subtitle="Tudo aqui é guardado no banco. Não existe arquivo de configuração para editar."
      />

      <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
        <Card className="p-5">
          <Label as="h2">servidores</Label>
          {servers.length === 0 ? (
            <Empty hint="Crie o primeiro em “Novo servidor”.">
              Nenhum servidor cadastrado.
            </Empty>
          ) : (
            <ul className="mt-3 divide-y divide-borda">
              {servers.map((s) => (
                <ServerRow key={s.id} s={s} onChanged={reload} />
              ))}
            </ul>
          )}
        </Card>

        <LookCard />
        <SecurityCard />
        <ChangePassword />
        <CurseForgeCard />
        <TokensCard />

        <Card className="p-5">
          <Label as="h2">esta máquina</Label>
          <dl className="mt-3 grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3">
            <TemplateField label="RAM para os servidores">
              {system.containers_ram_total_mb > 0
                ? gb(system.containers_ram_total_mb)
                : "o docker não informou"}
            </TemplateField>
            <TemplateField label="RAM em uso agora">
              {gb(system.containers_ram_used_mb)}
            </TemplateField>
            <TemplateField label="CPUs">
              {system.containers_cpus > 0 ? system.containers_cpus : "—"}
            </TemplateField>
            <TemplateField label="docker">{system.docker_version || "—"}</TemplateField>
            <TemplateField label="RAM do controlador">
              {system.controller_rss_mb.toFixed(0)} MB
            </TemplateField>
            <TemplateField label="goroutines">{system.controller_goroutines}</TemplateField>
            <TemplateField label="sistema">{system.system}</TemplateField>
            <TemplateField label="pasta de dados" title={system.data_dir}>
              {system.data_dir}
            </TemplateField>
            <TemplateField label="rede docker">{system.docker_network}</TemplateField>
            <TemplateField label="versão">{system.version}</TemplateField>
          </dl>
        </Card>

        <Card className="p-5">
          <Label as="h2">precisa reiniciar o painel</Label>
          <p className="mt-2 max-w-[68ch] text-sm leading-relaxed text-fraco">
            A porta do painel ({system.panel_port}) e a pasta de dados vêm da
            linha de comando, não do banco — mudar isso exige reiniciar o
            processo com <code className="font-mono">--port</code> ou{" "}
            <code className="font-mono">--data</code>. O painel não finge que
            aplicou algo que depende de reinício.
          </p>
          <p className="mt-2 max-w-[68ch] text-meta text-tenue">
            Portas de jogo publicadas nesta máquina: {system.game_port_min}–
            {system.game_port_max}. Para usar outra faixa, publique as portas
            onde o painel roda e suba de novo com{" "}
            <code className="font-mono">--game-port-min</code> e{" "}
            <code className="font-mono">--game-port-max</code>.
          </p>
        </Card>

        <SignOutCard />
      </div>
    </>
  );
}

function ServerRow({ s, onChanged }: { s: Server; onChanged: () => void }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="flex items-center gap-2 text-sm font-medium">
          <span className="truncate">{s.name}</span>
          {s.demo && <Badge>demonstração</Badge>}
        </p>
        <p className="text-meta text-tenue">
          desliga vazio após {s.idle_minutes} min · carência{" "}
          {s.grace_minutes} min · {s.memory} ·{" "}
          {s.whitelist.length === 0
            ? "ninguém na lista"
            : `${s.whitelist.length} na lista de quem pode jogar`}
        </p>
      </div>
      <div className="w-full max-w-[14rem] shrink-0">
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

function LookCard() {
  const ui = currentUi();
  const [tema, setTemaState] = useState<Tema>(() => currentTema());
  const temas: { key: Tema; name: string; hint: string }[] = [
    { key: "auto", name: "Automático", hint: "segue o sistema" },
    { key: "claro", name: "Claro", hint: "sempre claro" },
    { key: "escuro", name: "Escuro", hint: "sempre escuro" },
  ];
  const options = [
    {
      key: "limpo" as const,
      name: "Limpo",
      hint: "ícones de traço, só os rostos em pixel",
    },
    {
      key: "pixel" as const,
      name: "Pixel",
      hint: "ícones em pixel art, no clima do Minecraft",
    },
  ];
  return (
    <Card className="p-5">
      <Label as="h2">aparência</Label>
      <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
        Tema e acabamento ficam guardados neste navegador. Os dois jeitos
        mostram a mesma informação, no mesmo tamanho de letra: muda só o
        acabamento dos ícones.
      </p>

      <p className="mt-4 text-micro font-medium tracking-wide text-tenue uppercase">
        tema
      </p>
      <div role="radiogroup" aria-label="tema" className="mt-2 flex flex-wrap gap-2">
        {temas.map((t) => (
          <button
            key={t.key}
            role="radio"
            aria-checked={tema === t.key}
            onClick={() => {
              setTema(t.key);
              setTemaState(t.key);
            }}
            className={[
              "min-w-[8rem] flex-1 rounded-lg border p-3 text-left transition-colors",
              tema === t.key
                ? "border-tinta bg-realce"
                : "border-borda hover:border-borda-forte",
            ].join(" ")}
          >
            <p className="text-sm font-medium">{t.name}</p>
            <p className="text-meta text-tenue">{t.hint}</p>
          </button>
        ))}
      </div>

      <p className="mt-5 text-micro font-medium tracking-wide text-tenue uppercase">
        jeito dos ícones
      </p>
      <div role="radiogroup" aria-label="jeito dos ícones" className="mt-2 flex flex-wrap gap-2">
        {options.map((o) => (
          <button
            key={o.key}
            role="radio"
            aria-checked={ui === o.key}
            onClick={() => ui !== o.key && setUi(o.key)}
            className={[
              "min-w-[11rem] flex-1 rounded-lg border p-3 text-left transition-colors",
              ui === o.key
                ? "border-tinta bg-realce"
                : "border-borda hover:border-borda-forte",
            ].join(" ")}
          >
            <p className="text-sm font-medium">{o.name}</p>
            <p className="text-meta text-tenue">{o.hint}</p>
          </button>
        ))}
      </div>
    </Card>
  );
}

function SignOutCard({ onDone }: { onDone?: () => void }) {
  return (
    <Card className="p-5 md:hidden">
      <Button
        icon={<LogOut size={14} strokeWidth={1.75} />}
        onClick={async () => {
          await api.signOut();
          if (onDone) onDone();
          window.location.href = "/";
        }}
      >
        Sair do painel
      </Button>
    </Card>
  );
}

function SecurityCard() {
  const [info, setInfo] = useState<Security | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function refresh() {
    try {
      setInfo(await api.security());
    } catch {
      setInfo(null);
    }
  }

  useEffect(() => {
    refresh();
  }, []);

  async function change(on: boolean) {
    setSaving(true);
    setError("");
    try {
      await api.setLocalOnly(on);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="p-5" id="seguranca">
      <Label as="h2">quem pode abrir o painel</Label>
      <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
        Ligado, o painel só atende quem vem da rede de casa, do próprio
        computador ou do Tailscale — qualquer outro endereço leva um 403 antes
        de chegar na tela de senha. É a tranca que continua valendo se a porta
        ficar aberta no roteador por esquecimento.
      </p>

      {info?.from_internet && (
        <div className="mt-3">
          <Notice tone="warning">
            Você está acessando de <strong>{info.remote_ip}</strong>, que está
            fora da rede local. Ligar a tranca agora deixaria você mesmo do lado
            de fora, então o painel não deixa: faça isso de casa ou pelo
            Tailscale.
          </Notice>
        </div>
      )}

      <div className="mt-4">
        <Toggle
          label="Só rede local e Tailscale"
          description={
            info?.local_only
              ? "ligado: acesso pela internet recusado com 403"
              : "desligado: qualquer endereço chega na tela de senha"
          }
          on={info?.local_only ?? false}
          disabled={saving || info === null || info.from_internet}
          onChange={change}
        />
      </div>

      {info && !info.from_internet && (
        <p className="mt-2 text-meta text-tenue">
          seu endereço agora: <code className="font-mono">{info.remote_ip}</code>{" "}
          (rede local)
        </p>
      )}

      <p className="mt-4 max-w-[68ch] text-meta text-tenue">
        Independente disso, a tela de senha conta as tentativas erradas por
        endereço: depois de algumas, o endereço fica alguns minutos de castigo,
        e cada bloqueio aparece na Atividade. Acertar a senha zera a contagem.
      </p>

      {error && (
        <div className="mt-2">
          <ErrorText>{error}</ErrorText>
        </div>
      )}
    </Card>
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
      <Label as="h2">senha do painel</Label>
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
            <span className="text-meta text-noar">
              trocada — as outras sessões foram derrubadas
            </span>
          )}
        </div>
      </form>
      {error && <div className="mt-3">
        <ErrorText>{error}</ErrorText>
      </div>}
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
      <Label as="h2">tokens de acesso</Label>
      <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
        Para o que não é navegador: scripts, o cliente de um amigo e o servidor
        MCP. Use no cabeçalho{" "}
        <code className="font-mono">Authorization: Bearer …</code>. O painel
        guarda só o hash.
      </p>

      {freshToken && (
        <div className="mt-4 rounded-lg border border-borda bg-elevada p-3">
          <p className="text-meta font-medium text-tinta">
            Token criado — copie agora, ele não aparece de novo:
          </p>
          <div className="mt-2 flex items-center gap-2">
            <code className="min-w-0 flex-1 truncate font-mono text-meta text-fraco">
              {freshToken}
            </code>
            <Button
              size="sm"
              icon={<Copy size={13} strokeWidth={1.9} />}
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
      {error && <div className="mt-2">
        <ErrorText>{error}</ErrorText>
      </div>}

      {tokens && tokens.length > 0 && (
        <ul className="mt-5 divide-y divide-borda border-t border-borda pt-1">
          {tokens.map((t) => (
            <li
              key={t.id}
              className="flex flex-wrap items-center justify-between gap-3 py-2.5"
            >
              <div className="min-w-0">
                <p className="flex items-center gap-2 text-sm font-medium">
                  <KeyRound size={13} strokeWidth={1.9} className="text-tenue" />
                  {t.name}
                  {t.revoked && <Badge>revogado</Badge>}
                </p>
                <p className="text-meta text-tenue">
                  <code className="font-mono">{t.prefix}…</code> · {t.scope} ·
                  criado {dateTime(t.created_at)}
                  {t.used_at ? ` · usado ${dateTime(t.used_at)}` : " · nunca usado"}
                </p>
              </div>
              {!t.revoked && (
                <Button
                  size="sm"
                  icon={<Trash2 size={13} strokeWidth={1.9} />}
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
      <Label as="h2">chave do CurseForge</Label>
      <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
        O Modrinth é aberto e já funciona. O CurseForge exige uma chave de API
        por instalação — pegue a sua em{" "}
        <code className="font-mono">console.curseforge.com</code> e cole aqui.
        O painel guarda a chave no banco e passa para o servidor; ela nunca
        volta para a tela.
      </p>
      <p className="mt-2 text-meta text-fraco">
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
      {saved && <p className="mt-2 text-meta text-noar">guardada</p>}
      {error && <div className="mt-2">
        <ErrorText>{error}</ErrorText>
      </div>}
      <p className="mt-3 text-meta text-tenue">
        Mod do CurseForge não entra no pack .mrpack do cliente: a licença deles
        não deixa redistribuir o arquivo por link.
      </p>
    </Card>
  );
}
