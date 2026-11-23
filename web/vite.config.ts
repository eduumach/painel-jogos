import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: { outDir: "dist", emptyOutDir: true },
  server: {
    port: 5180,
    // `npm run dev` fala com o controlador rodando em container na 8099.
    proxy: {
      "/api": { target: "http://localhost:8099", changeOrigin: true },
    },
  },
});
