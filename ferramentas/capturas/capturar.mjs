// Tira screenshots de todas as telas do painel, em claro e escuro, mais uma
// em largura de celular.
//
// O enquadramento é feito medindo a altura real da página e ajustando a
// viewport antes de capturar — em vez de usar fullPage, que estragaria a
// barra lateral (ela é `position: fixed` e ficaria só no topo da imagem).

import { mkdir, writeFile } from "node:fs/promises";
import puppeteer from "puppeteer-core";

const BASE = process.env.PAINEL_URL ?? "http://127.0.0.1:8099";
const SENHA = process.env.PAINEL_SENHA ?? "";
const SAIDA = process.env.SAIDA ?? "/capturas";
const ALTURA_MAX = 4200;

const TAMANHOS = [
  { nome: "desktop", largura: 1440, altura: 900 },
  { nome: "celular", largura: 390, altura: 844 },
];

const esperar = (ms) => new Promise((r) => setTimeout(r, ms));

async function enquadrar(pagina, largura, alturaMin) {
  // Volta ao tamanho base antes de medir: a página tem `min-h-dvh`, então
  // medir com a viewport esticada da captura anterior faria a altura crescer
  // sozinha a cada tela.
  await pagina.setViewport({ width: largura, height: alturaMin, deviceScaleFactor: 2 });
  await esperar(250);

  // Mede a página e cresce a viewport até ela caber inteira.
  const altura = await pagina.evaluate(() =>
    Math.ceil(
      Math.max(
        document.body.scrollHeight,
        document.documentElement.scrollHeight,
      ),
    ),
  );
  const alvo = Math.min(ALTURA_MAX, Math.max(alturaMin, altura + 8));
  await pagina.setViewport({ width: largura, height: alvo, deviceScaleFactor: 2 });
  await esperar(350);
}

async function capturar(pagina, arquivo, largura, alturaMin) {
  await enquadrar(pagina, largura, alturaMin);
  await pagina.screenshot({ path: `${SAIDA}/${arquivo}`, captureBeyondViewport: false });
  console.log("  ->", arquivo);
}

const navegador = await puppeteer.launch({
  executablePath: process.env.CHROME,
  args: [
    "--no-sandbox",
    "--disable-dev-shm-usage",
    "--hide-scrollbars",
    "--force-device-scale-factor=2",
    "--font-render-hinting=none",
  ],
});

await mkdir(SAIDA, { recursive: true });
const feitos = [];

try {
  for (const tema of ["claro", "escuro"]) {
    for (const tam of TAMANHOS) {
      // Só vale a pena uma passada de celular: o visual é o mesmo.
      if (tam.nome === "celular" && tema === "escuro") continue;

      // Contexto isolado por passada: senão o cookie da passada anterior
      // continua valendo e a tela de entrada nunca aparece.
      const contexto = await navegador.createBrowserContext();
      const pagina = await contexto.newPage();
      await pagina.setViewport({
        width: tam.largura,
        height: tam.altura,
        deviceScaleFactor: 2,
      });
      await pagina.emulateMediaFeatures([
        { name: "prefers-color-scheme", value: tema === "escuro" ? "dark" : "light" },
      ]);
      pagina.on("pageerror", (e) => console.error("  erro na página:", e.message));

      const sufixo = tam.nome === "celular" ? "celular" : tema;
      console.log(`\n[${tema} / ${tam.nome}]`);

      // 1. tela de entrada (antes do login)
      await pagina.goto(`${BASE}/`, { waitUntil: "networkidle2" });
      await esperar(600);
      const nomeEntrada = `01-entrada-${sufixo}.png`;
      await capturar(pagina, nomeEntrada, tam.largura, tam.altura);
      feitos.push(nomeEntrada);

      // login pela própria tela, como um humano faria
      await pagina.type('input[type="password"]', SENHA, { delay: 8 });
      await Promise.all([
        pagina.click('button[type="submit"]'),
        pagina.waitForNetworkIdle({ idleTime: 700 }).catch(() => {}),
      ]);
      await esperar(1800);

      // descobre um servidor para a tela de detalhe: o que está no ar, se houver
      const alvo = await pagina.evaluate(async () => {
        const r = await fetch("/api/servidores");
        const s = await r.json();
        if (!Array.isArray(s) || s.length === 0) return null;
        return (s.find((x) => x.estado === "no_ar") ?? s[0]).id;
      });

      const telas = [
        { nome: "02-servidores", rota: "/" },
        { nome: "03-servidor", rota: alvo ? `/servidor/${alvo}` : "/" },
        { nome: "04-jogadores", rota: "/jogadores" },
        { nome: "05-atividade", rota: "/atividade" },
        { nome: "06-configuracoes", rota: "/configuracoes" },
        { nome: "07-novo-servidor", rota: "/novo" },
      ];

      for (const t of telas) {
        await pagina.goto(`${BASE}${t.rota}`, { waitUntil: "networkidle2" });
        // dá tempo do SSE entregar o primeiro estado e das listas carregarem
        await esperar(1600);
        const arquivo = `${t.nome}-${sufixo}.png`;
        await capturar(pagina, arquivo, tam.largura, tam.altura);
        feitos.push(arquivo);
      }

      // 08: formulário do template preenchido, para mostrar os campos
      await pagina.goto(`${BASE}/novo`, { waitUntil: "networkidle2" });
      await esperar(1200);
      const clicou = await pagina.evaluate(() => {
        const b = document.querySelector("main button");
        if (!b) return false;
        b.click();
        return true;
      });
      if (clicou) {
        await esperar(900);
        await pagina.evaluate(() => {
          const campos = document.querySelectorAll("input, select");
          const nome = campos[0];
          if (nome) {
            nome.value = "Minecraft da Galera";
            nome.dispatchEvent(new Event("input", { bubbles: true }));
          }
          const todos = [...document.querySelectorAll("input")];
          const wl = todos[todos.length - 1];
          if (wl) {
            wl.value = "Edu, Rafa, Bia, Léo";
            wl.dispatchEvent(new Event("input", { bubbles: true }));
          }
        });
        await esperar(700);
        const arquivo = `08-novo-preenchido-${sufixo}.png`;
        await capturar(pagina, arquivo, tam.largura, tam.altura);
        feitos.push(arquivo);
      }

      await pagina.close();
      await contexto.close();
    }
  }

  await writeFile(`${SAIDA}/indice.txt`, feitos.join("\n") + "\n");
  console.log(`\n${feitos.length} imagens em ${SAIDA}`);
} finally {
  await navegador.close();
}
