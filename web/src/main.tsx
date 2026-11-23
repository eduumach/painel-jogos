import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@fontsource-variable/inter";
import "./index.css";
import { App } from "./App";
import { currentUi } from "./variant";
import { applyTema, currentTema } from "./tema";

document.documentElement.dataset.ui = currentUi();
applyTema(currentTema());

createRoot(document.getElementById("raiz")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
