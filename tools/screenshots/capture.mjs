import { mkdir, writeFile } from "node:fs/promises";
import puppeteer from "puppeteer-core";

const BASE = process.env.PANEL_URL ?? "http://127.0.0.1:8099";
const PASSWORD = process.env.PANEL_PASSWORD ?? "";
const OUT_DIR = process.env.OUT_DIR ?? "/capturas";
const SCALE = Number(process.env.SCALE ?? 2);
const MAX_HEIGHT = 4200;

const VARIANTS = (
  process.env.VARIANTS ?? "light:1440:light,dark:1440:dark,mobile:390:light"
)
  .split(",")
  .map((spec) => {
    const [suffix, width, theme] = spec.split(":");
    return { suffix, width: Number(width), theme };
  });

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

const READY = { waitUntil: "domcontentloaded", timeout: 60000 };

async function open(page, url) {
  for (let attempt = 1; ; attempt++) {
    try {
      await page.goto(url, READY);
      return;
    } catch (e) {
      if (attempt >= 3) throw e;
      console.error("  tentando de novo:", e.message);
      await wait(1500);
    }
  }
}

async function fitViewport(page, width, minHeight) {
  // Measure from the base height: the page is min-h-dvh, so measuring with a
  // viewport already stretched by the previous shot grows it screen by screen.
  await page.setViewport({ width, height: minHeight, deviceScaleFactor: SCALE });
  await wait(250);
  const height = await page.evaluate(() =>
    Math.ceil(
      Math.max(document.body.scrollHeight, document.documentElement.scrollHeight),
    ),
  );
  const target = Math.min(MAX_HEIGHT, Math.max(minHeight, height + 8));
  await page.setViewport({ width, height: target, deviceScaleFactor: SCALE });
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
    "--font-render-hinting=none",
  ],
});

await mkdir(OUT_DIR, { recursive: true });
const taken = [];

try {
  for (const variant of VARIANTS) {
    const { suffix, width, theme } = variant;
    const minHeight = width < 500 ? 844 : 900;

    const context = await browser.createBrowserContext();
    const page = await context.newPage();
    await page.setViewport({ width, height: minHeight, deviceScaleFactor: SCALE });
    await page.emulateMediaFeatures([
      { name: "prefers-color-scheme", value: theme === "dark" ? "dark" : "light" },
    ]);
    page.on("pageerror", (e) => console.error("  erro na página:", e.message));

    console.log(`\n[${suffix} / ${width} / ${theme}]`);

    await open(page, `${BASE}/`);
    await wait(600);
    const signinFile = `01-signin-${suffix}.png`;
    await shoot(page, signinFile, width, minHeight);
    taken.push(signinFile);

    await page.type('input[type="password"]', PASSWORD, { delay: 8 });
    await Promise.all([
      page.click('button[type="submit"]'),
      page.waitForNetworkIdle({ idleTime: 700 }).catch(() => {}),
    ]);
    await wait(1800);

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
      await open(page, `${BASE}${t.route}`);
      await wait(1600);
      const file = `${t.name}-${suffix}.png`;
      await shoot(page, file, width, minHeight);
      taken.push(file);
    }

    if (target) {
      await open(page, `${BASE}/server/${target}`);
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
        await wait(2200);
        const file = `09-mods-${suffix}.png`;
        await shoot(page, file, width, minHeight);
        taken.push(file);
      }
    }

    await open(page, `${BASE}/new`);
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
      await shoot(page, file, width, minHeight);
      taken.push(file);
    }

    await page.close();
    await context.close();
  }

  await writeFile(`${OUT_DIR}/index.txt`, taken.join("\n") + "\n");
  console.log(`\n${taken.length} imagens em ${OUT_DIR}`);
} finally {
  await browser.close();
}
