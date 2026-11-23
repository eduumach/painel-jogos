// Tira screenshots de todas as screens do painel, em light e dark, mais uma
// em width de mobile.
//
// O enquadramento é feito medindo a height real da página e ajustando a
// viewport antes de shoot — em vez de usar fullPage, que estragaria a
// barra lateral (ela é `position: fixed` e ficaria só no topo da imagem).

import { mkdir, writeFile } from "node:fs/promises";
import puppeteer from "puppeteer-core";

const BASE = process.env.PANEL_URL ?? "http://127.0.0.1:8099";
const PASSWORD = process.env.PANEL_PASSWORD ?? "";
const OUT_DIR = process.env.OUT_DIR ?? "/capturas";
const MAX_HEIGHT = 4200;

const SIZES = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "mobile", width: 390, height: 844 },
];

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

async function fitViewport(page, width, minHeight) {
  // Volta ao sizeanho base antes de medir: a página tem `min-h-dvh`, então
  // medir com a viewport esticada da captura anterior faria a height crescer
  // sozinha a cada tela.
  await page.setViewport({ width: width, height: minHeight, deviceScaleFactor: 2 });
  await wait(250);

  // Mede a página e cresce a viewport até ela caber inteira.
  const height = await page.evaluate(() =>
    Math.ceil(
      Math.max(
        document.body.scrollHeight,
        document.documentElement.scrollHeight,
      ),
    ),
  );
  const target = Math.min(MAX_HEIGHT, Math.max(minHeight, height + 8));
  await page.setViewport({ width: width, height: target, deviceScaleFactor: 2 });
  await wait(350);
}

async function shoot(page, file, width, minHeight) {
  await fitViewport(page, width, minHeight);
  await page.screenshot({ path: `${OUT_DIR}/${file}`, captureBeyondViewport: false });
  console.log("  ->", file);
}

const browser = await puppeteer.launch({
  executablePath: process.env.CHROME,
  args: [
    "--no-sandbox",
    "--disable-dev-shm-usage",
    "--hide-scrollbars",
    "--force-device-scale-factor=2",
    "--font-render-hinting=none",
  ],
});

await mkdir(OUT_DIR, { recursive: true });
const taken = [];

try {
  for (const theme of ["light", "dark"]) {
    for (const size of SIZES) {
      // Só vale a pena uma passada de mobile: o visual é o mesmo.
      if (size.name === "mobile" && theme === "dark") continue;

      // Contexto isolado por passada: senão o cookie da passada anterior
      // continua valendo e a tela de entrada nunca aparece.
      const context = await browser.createBrowserContext();
      const page = await context.newPage();
      await page.setViewport({
        width: size.width,
        height: size.height,
        deviceScaleFactor: 2,
      });
      await page.emulateMediaFeatures([
        { name: "prefers-color-scheme", value: theme === "dark" ? "dark" : "light" },
      ]);
      page.on("pageerror", (e) => console.error("  erro na página:", e.message));

      const suffix = size.name === "mobile" ? "mobile" : theme;
      console.log(`\n[${theme} / ${size.name}]`);

      // 1. tela de entrada (antes do login)
      await page.goto(`${BASE}/`, { waitUntil: "networkidle2" });
      await wait(600);
      const signinFile = `01-signin-${suffix}.png`;
      await shoot(page, signinFile, size.width, size.height);
      taken.push(signinFile);

      // login pela própria tela, como um humano faria
      await page.type('input[type="password"]', PASSWORD, { delay: 8 });
      await Promise.all([
        page.click('button[type="submit"]'),
        page.waitForNetworkIdle({ idleTime: 700 }).catch(() => {}),
      ]);
      await wait(1800);

      // descobre um servidor para a tela de detalhe: o que está no ar, se houver
      const wanted = process.env.TARGET_SERVER ?? "";
      const target = await page.evaluate(async (wanted) => {
        const r = await fetch("/api/servers");
        const s = await r.json();
        if (!Array.isArray(s) || s.length === 0) return null;
        if (wanted && s.some((x) => x.id === wanted)) return wanted;
        return (s.find((x) => x.state === "running") ?? s[0]).id;
      }, wanted);

      const screens = [
        { name: "02-servers", route: "/" },
        { name: "03-server", route: target ? `/server/${target}` : "/" },
        { name: "04-players", route: "/players" },
        { name: "05-activity", route: "/activity" },
        { name: "06-settings", route: "/settings" },
        { name: "07-new-server", route: "/new" },
      ];

      for (const t of screens) {
        await page.goto(`${BASE}${t.route}`, { waitUntil: "networkidle2" });
        // dá tempo do SSE entregar o primeiro estado e das listas carregarem
        await wait(1600);
        const file = `${t.name}-${suffix}.png`;
        await shoot(page, file, size.width, size.height);
        taken.push(file);
      }

      // 09: a aba de mods, que precisa de um clique
      if (target) {
        await page.goto(`${BASE}/server/${target}`, { waitUntil: "networkidle2" });
        await wait(1200);
        const openedMods = await page.evaluate(() => {
          const b = [...document.querySelectorAll("nav button")].find(
            (x) => x.textContent.trim() === "Mods",
          );
          if (!b) return false;
          b.click();
          return true;
        });
        if (openedMods) {
          await wait(2000);
          const file = `09-mods-${suffix}.png`;
          await shoot(page, file, size.width, size.height);
          taken.push(file);
        }
      }

      // 08: formulário do template preenchido, para mostrar os campos
      await page.goto(`${BASE}/new`, { waitUntil: "networkidle2" });
      await wait(1200);
      const clicked = await page.evaluate(() => {
        const b = document.querySelector("main button");
        if (!b) return false;
        b.click();
        return true;
      });
      if (clicked) {
        await wait(900);
        await page.evaluate(() => {
          const fields = document.querySelectorAll("input, select");
          const first = fields[0];
          if (first) {
            first.value = "Minecraft da Galera";
            first.dispatchEvent(new Event("input", { bubbles: true }));
          }
          const all = [...document.querySelectorAll("input")];
          const wl = all[all.length - 1];
          if (wl) {
            wl.value = "Edu, Rafa, Bia, Léo";
            wl.dispatchEvent(new Event("input", { bubbles: true }));
          }
        });
        await wait(700);
        const file = `08-new-filled-${suffix}.png`;
        await shoot(page, file, size.width, size.height);
        taken.push(file);
      }

      await page.close();
      await context.close();
    }
  }

  await writeFile(`${OUT_DIR}/index.txt`, taken.join("\n") + "\n");
  console.log(`\n${taken.length} imagens em ${OUT_DIR}`);
} finally {
  await browser.close();
}
