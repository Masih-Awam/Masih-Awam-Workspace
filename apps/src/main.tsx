import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app/App";
import { consumeDesktopLaunchMarker, installDesktopGuards, signalWailsRuntimeReady } from "./adapters/desktop-api";
import "./index.css";

window.addEventListener("vite:preloadError", (event) => {
  try {
    const key = "mawam_chunk_reload_at";
    const last = Number(sessionStorage.getItem(key) ?? "0");
    if (!last || Date.now() - last > 10_000) {
      sessionStorage.setItem(key, String(Date.now()));
      event.preventDefault();
      window.location.reload();
    }
  } catch {
    // If sessionStorage is blocked, let the error boundary display the reload prompt.
  }
});

consumeDesktopLaunchMarker();
installDesktopGuards();
signalWailsRuntimeReady();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
