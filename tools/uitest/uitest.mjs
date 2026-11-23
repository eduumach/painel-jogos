// Teste de interface de verdade: dirige o painel num Chromium headless e
// confere o ciclo que o Edu travou — criar um servidor pela tela, remover, e
// criar outro na mesma porta.
//
// Roda contra o painel no ar: PANEL_URL + PANEL_PASSWORD.

import puppeteer from "puppeteer-core";

const BASE = process.env.PANEL_URL ?? "http://127.0.0.1:8099";
const PASSWORD = process.env.PANEL_PASSWORD ?? "";
if (!PASSWORD) {
  console.error("falta PANEL_PASSWORD: a senha do painel vem do ambiente, nunca do código");
  process.exit(2);
}
const PORT = process.env.TEST_PORT ?? "25570";

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
let failures = 0;

function check(ok, label) {
  console.log(`${ok ? "  ok  " : "  FALHOU "} ${label}`);
  if (!ok) failures++;
}

async function signIn(page) {
  await page.goto(`${BASE}/`, { waitUntil: "networkidle2" });
  await wait(600);
  const needsLogin = await page.$('input[type="password"]');
  if (needsLogin) {
    await page.type('input[type="password"]', PASSWORD, { delay: 5 });
    await Promise.all([
      page.click('button[type="submit"]'),
      page.waitForNetworkIdle({ idleTime: 700 }).catch(() => {}),
    ]);
    await wait(1500);
  }
}

// setField writes into the input whose label matches, the way a person would.
async function setField(page, labelText, value) {
  const done = await page.evaluate(
    (labelText, value) => {
      const labels = [...document.querySelectorAll("label")];
      const target = labels.find((l) =>
        l.textContent.toLowerCase().includes(labelText.toLowerCase()),
      );
      if (!target) return false;
      const input = target.querySelector("input, select");
      if (!input) return false;
      const proto =
        input.tagName === "SELECT"
          ? window.HTMLSelectElement.prototype
          : window.HTMLInputElement.prototype;
      const setter = Object.getOwnPropertyDescriptor(proto, "value").set;
      setter.call(input, value);
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(new Event("change", { bubbles: true }));
      return true;
    },
    labelText,
    value,
  );
  check(done, `preencheu "${labelText}" com "${value}"`);
  await wait(250);
}

async function createServer(page, name) {
  await page.goto(`${BASE}/new`, { waitUntil: "networkidle2" });
  await wait(1200);

  const picked = await page.evaluate(() => {
    const b = document.querySelector("main button");
    if (!b) return false;
    b.click();
    return true;
  });
  check(picked, "escolheu o template do Minecraft");
  await wait(900);

  await setField(page, "nome do servidor", name);
  await setField(page, "porta do jogo", PORT);
  await setField(page, "quem pode jogar", "Edu");
  await wait(600);

  const preview = await page.evaluate(() => document.body.innerText);
  check(
    !preview.includes("preencha o nome"),
    'o bloco "como vai ficar" enxergou o nome digitado',
  );

  const enabled = await page.evaluate(() => {
    const b = [...document.querySelectorAll("button")].find((x) =>
      x.textContent.trim().startsWith("Criar servidor"),
    );
    return b ? !b.disabled : null;
  });
  check(enabled === true, "o botão Criar servidor ficou habilitado");

  await page.evaluate(() => {
    [...document.querySelectorAll("button")]
      .find((x) => x.textContent.trim().startsWith("Criar servidor"))
      ?.click();
  });
  await wait(2500);

  const url = page.url();
  check(/\/server\/[a-z0-9-]+$/.test(url), `foi para a tela do servidor (${url})`);
  return url.split("/").pop();
}

async function removeServer(page, id) {
  await page.goto(`${BASE}/server/${id}`, { waitUntil: "networkidle2" });
  await wait(1500);

  await page.evaluate(() => {
    [...document.querySelectorAll("button")]
      .find((x) => x.textContent.trim() === "Remover")
      ?.click();
  });
  await wait(500);

  const warns = await page.evaluate(() => document.body.innerText);
  check(
    warns.includes("O mundo continua em"),
    "a tela avisa onde a pasta de dados vai ficar",
  );

  await page.evaluate(() => {
    [...document.querySelectorAll("button")]
      .find((x) => x.textContent.trim() === "Confirmar")
      ?.click();
  });
  await wait(2500);
}

const browser = await puppeteer.launch({
  executablePath: process.env.CHROME,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

try {
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 1000 });
  page.on("pageerror", (e) => {
    console.log("  FALHOU  erro de JS na página:", e.message);
    failures++;
  });

  await signIn(page);

  console.log("\n[1] criar um servidor pela tela");
  const first = await createServer(page, "Teste UI Um");

  console.log("\n[2] remover pela tela");
  await removeServer(page, first);
  const afterRemove = await page.evaluate(async () => {
    const r = await fetch("/api/servers");
    return (await r.json()).map((s) => s.id);
  });
  check(!afterRemove.includes(first), "o servidor saiu da lista");

  console.log("\n[3] criar outro na MESMA porta, logo depois");
  const second = await createServer(page, "Teste UI Dois");
  const final = await page.evaluate(async () => {
    const r = await fetch("/api/servers");
    return await r.json();
  });
  const created = final.find((s) => s.id === second);
  check(!!created, "o segundo servidor foi criado");
  check(
    created?.game_port === Number(PORT),
    `ficou na porta ${PORT} (veio ${created?.game_port})`,
  );

  console.log("\n[4] limpando o que o teste criou");
  await page.evaluate(
    async (id) => fetch(`/api/servers/${id}`, { method: "DELETE" }),
    second,
  );
  await wait(1000);
} finally {
  await browser.close();
}

console.log(failures === 0 ? "\nTUDO OK" : `\n${failures} VERIFICAÇÃO(ÕES) FALHOU(ARAM)`);
process.exit(failures === 0 ? 0 : 1);
