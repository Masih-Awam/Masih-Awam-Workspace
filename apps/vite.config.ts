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
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: "vendor-react", test: /node_modules[\\/](react|react-dom|react-router|react-router-dom|scheduler)[\\/]/ },
            { name: "vendor-radix", test: /node_modules[\\/](radix-ui|@radix-ui|@floating-ui)[\\/]/ },
            { name: "vendor-xyflow", test: /node_modules[\\/](@xyflow|d3-|internmap|robust-predicates)[\\/]/ },
            { name: "vendor-otel", test: /node_modules[\\/]@opentelemetry[\\/]/ },
            { name: "vendor-icons", test: /node_modules[\\/](lucide-react|simple-icons)[\\/]/ },
            { name: "vendor-tailwind", test: /node_modules[\\/]tailwindcss[\\/]/ },
            { name: "vendor-codemirror", test: /node_modules[\\/](@codemirror|@lezer|crelt|style-mod|w3c-keyname)[\\/]/ },
          ],
        },
      },
    },
  },
  test: {
    // The widgets' Tailwind engine reads Tailwind's own stylesheets as text, so tests must not blank them out.
    css: { include: [/tailwindcss\/(preflight|theme|utilities)\.css/] },
  },
});
