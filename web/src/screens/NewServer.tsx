import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Check, ChevronRight } from "../icons";
import { ApiError, api, type TemplateField, type Template } from "../api";
import {
  Notice,
  Button,
  Card,
  TextField,
  Label,
  Select,
  PageTitle,
  Empty,
  CardsSkeleton,
} from "../components/base";

export function NewServer() {
  const navigate = useNavigate();
  const [templates, setTemplates] = useState<Template[] | null>(null);
  const [range, setRange] = useState<[number, number]>([25565, 25570]);
  const [chosen, setChosen] = useState<Template | null>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [existingDir, setExistingDir] = useState("");
  const [reuseDir, setReuseDir] = useState(false);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    api
      .templates()
      .then((r) => {
        setTemplates(r.templates ?? []);
        setRange([r.game_port_min, r.game_port_max]);
      })
      .catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, []);

  function choose(t: Template) {
    setChosen(t);
    setError("");
    setExistingDir("");
    setReuseDir(false);
    const iniciais: Record<string, string> = {};
    for (const c of t.fields) iniciais[c.key] = c.default ?? "";
    setValues(iniciais);
  }

  const nameValue = chosen ? valueByAttribute(chosen, values, "name") : "";
  const portValue = chosen ? valueByAttribute(chosen, values, "game_port") : "";
  const suggestedId = useMemo(() => slugify(nameValue), [nameValue]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    if (!chosen) return;
    setCreating(true);
    setError("");
    try {
      const s = await api.createServer(chosen.id, suggestedId, values, reuseDir);
      navigate(`/server/${s.id}`);
    } catch (err) {
      if (err instanceof ApiError && err.code === "data_dir_exists") {
        setExistingDir(String(err.body.data_dir ?? ""));
      }
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setCreating(false);
    }
  }

  if (!templates) {
    return (
      <>
        <PageTitle title="Novo servidor" />
        <CardsSkeleton rows={2} />
      </>
    );
  }

  if (!chosen) {
    return (
      <>
        <PageTitle
          title="Novo servidor"
          subtitle="Escolha o jogo. Cada jogo é um arquivo de template dentro do painel — não precisa editar nada à mão."
        />
        {error && (
          <div className="mb-4">
            <Notice tone="warning">{error}</Notice>
          </div>
        )}
        {templates.length === 0 ? (
          <Empty>Nenhum template disponível neste binário.</Empty>
        ) : (
          <div className="grid gap-3">
            {templates.map((t) => (
              <button
                key={t.id}
                onClick={() => choose(t)}
                className="group rounded-card border border-borda bg-superficie p-5 text-left transition-colors hover:border-borda-forte hover:bg-elevada"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="min-w-0">
                    <p className="text-lg font-semibold tracking-[-0.01em]">
                      {t.name}
                    </p>
                    <p className="mt-1 text-sm text-fraco">{t.description}</p>
                    <p className="mt-2 text-meta text-tenue">
                      {t.image}
                      {t.wake_on_connect && " · acorda quando alguém entra"}
                      {t.player_discovery?.length > 0 &&
                        ` · jogadores por ${t.player_discovery.join(" + ")}`}
                    </p>
                  </div>
                  <ChevronRight
                    size={16}
                    strokeWidth={1.75}
                    className="mt-1 shrink-0 text-tenue transition-colors group-hover:text-tinta"
                  />
                </div>
              </button>
            ))}
          </div>
        )}
      </>
    );
  }

  return (
    <>
      <button
        onClick={() => setChosen(null)}
        className="mb-5 text-meta text-fraco hover:text-tinta"
      >
        ← outro jogo
      </button>
      <PageTitle title={chosen.name} subtitle={chosen.description} />

      <form onSubmit={create} className="grid gap-4">
        <Card className="p-5">
          <Label>configuração</Label>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            {chosen.fields.map((c) => (
              <TemplateFieldInput
                key={c.key}
                field={c}
                value={values[c.key] ?? ""}
                onChanged={(v) => setValues((a) => ({ ...a, [c.key]: v }))}
              />
            ))}
          </div>
        </Card>

        <Card className="p-5">
          <Label>como vai ficar</Label>
          <dl className="mt-3 space-y-1.5 text-sm">
            <Row label="identificador">
              {suggestedId ? (
                <code className="font-mono text-meta">
                  {suggestedId} · painel-{suggestedId}
                </code>
              ) : (
                <span className="text-tenue">preencha o nome</span>
              )}
            </Row>
            <Row label="imagem">
              <code className="font-mono text-meta">{chosen.image}</code>
            </Row>
            <Row label="senha de administração">
              <span className="text-fraco">
                criada pelo painel, só ele usa
              </span>
            </Row>
          </dl>
          {Number(portValue) > 0 &&
            (Number(portValue) < range[0] || Number(portValue) > range[1]) && (
              <div className="mt-4">
                <Notice tone="warning">
                  A porta {portValue} está fora da faixa publicada nesta máquina
                  ({range[0]}–{range[1]}). O servidor sobe, mas ninguém de fora
                  consegue entrar enquanto essa porta não for publicada.
                </Notice>
              </div>
            )}
        </Card>

        {error && <Notice tone="warning">{error}</Notice>}

        {existingDir && (
          <Card className="p-5">
            <Label>a pasta já existe</Label>
            <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
              Tem um mundo em <code className="font-mono">{existingDir}</code>.
              O painel não apaga mundo sozinho: ou você reaproveita o que está
              lá, ou escolhe outro nome para o servidor.
            </p>
            <label className="mt-3 flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={reuseDir}
                onChange={(e) => setReuseDir(e.target.checked)}
                className="accent-current"
              />
              reaproveitar a pasta e o mundo que já estão lá
            </label>
          </Card>
        )}

        <div className="flex flex-wrap gap-2">
          <Button
            type="submit"
            variant="primary"
            icon={<Check size={14} strokeWidth={2} />}
            loading={creating}
            disabled={!suggestedId}
          >
            Criar servidor
          </Button>
          <Button type="button" onClick={() => setChosen(null)}>
            Cancelar
          </Button>
        </div>
        <p className="text-meta text-tenue">
          Criar não liga nada: o servidor nasce dormindo. A pasta de dados é
          criada vazia, e o servidor só é montado de verdade na primeira vez
          que ele ligar.
        </p>
      </form>
    </>
  );
}

function Row({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-2">
      <dt className="text-fraco">{label}</dt>
      <dd className="min-w-0 truncate">{children}</dd>
    </div>
  );
}

function TemplateFieldInput({
  field,
  value,
  onChanged,
}: {
  field: TemplateField;
  value: string;
  onChanged: (v: string) => void;
}) {
  if (field.type === "choice") {
    return (
      <Select
        label={field.label}
        help={field.help}
        options={field.options ?? []}
        value={value}
        onChange={(e) => onChanged(e.target.value)}
      />
    );
  }
  if (field.type === "bool") {
    return (
      <Select
        label={field.label}
        help={field.help}
        options={["false", "true"]}
        value={value || "false"}
        onChange={(e) => onChanged(e.target.value)}
      />
    );
  }
  return (
    <TextField
      label={field.label}
      help={field.help}
      type={field.type === "number" ? "number" : "text"}
      min={field.min}
      max={field.max}
      required={field.required}
      value={value}
      onChange={(e) => onChanged(e.target.value)}
      className={field.key === "whitelist" ? "sm:col-span-2" : undefined}
    />
  );
}

// Lê um campo pelo atributo que o template declara, não pelo nome da chave:
// a tela não pode saber que a chave do nome se chama "name".
export function valueByAttribute(
  t: Pick<Template, "fields">,
  values: Record<string, string>,
  attribute: string,
): string {
  const field = t.fields.find((f) => f.attribute === attribute);
  return (field ? values[field.key] : undefined) ?? "";
}

export function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 31)
    .replace(/-+$/, "");
}
