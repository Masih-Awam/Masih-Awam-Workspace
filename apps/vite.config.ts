import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  test: {
    // The widgets' Tailwind engine reads Tailwind's own stylesheets as text, so tests must not blank them out.
    css: { include: [/tailwindcss\/(theme|utilities)\.css/] },
  },
});
