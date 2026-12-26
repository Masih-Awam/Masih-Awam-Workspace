import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    host: "0.0.0.0",
    port: 3000,
    allowedHosts: true,
  },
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
            { name: "vendor-agentation", test: /node_modules[\\/]agentation[\\/]/ },
            { name: "vendor-simple-icons", test: /node_modules[\\/]simple-icons[\\/]/ },
            { name: "vendor-lucide-icons-1", test: /node_modules[\\/]lucide-react[\\/]dist[\\/]esm[\\/]icons[\\/][a-f]/ },
            { name: "vendor-lucide-icons-2", test: /node_modules[\\/]lucide-react[\\/]dist[\\/]esm[\\/]icons[\\/][g-m]/ },
            { name: "vendor-lucide-icons-3", test: /node_modules[\\/]lucide-react[\\/]dist[\\/]esm[\\/]icons[\\/][n-s]/ },
            { name: "vendor-lucide-icons-4", test: /node_modules[\\/]lucide-react[\\/]dist[\\/]esm[\\/]icons[\\/][t-z0-9]/ },
            { name: "vendor-lucide-core", test: /node_modules[\\/]lucide-react[\\/]dist[\\/]esm[\\/](createLucideIcon|Icon|defaultAttributes|shared|context)/ },
            { name: "vendor-tailwind", test: /node_modules[\\/]tailwindcss[\\/]/ },
            { name: "vendor-codemirror-core", test: /node_modules[\\/](@codemirror[\\/](state|view|commands|language|autocomplete|lint|search|merge)|crelt|style-mod|w3c-keyname|@lezer[\\/](common|highlight|lr))[\\/]/ },
            { name: "vendor-codemirror-langs", test: /node_modules[\\/](@codemirror[\\/]lang-|@codemirror[\\/]legacy-modes|@lezer[\\/])/ },
          ],
        },
      },
    },
  },
  test: {
    include: ["test/**/*.test.{ts,tsx}"],
    // The widgets' Tailwind engine reads Tailwind's own stylesheets as text, so tests must not blank them out.
    css: { include: [/tailwindcss\/(preflight|theme|utilities)\.css/] },
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      exclude: ["src/**/*.d.ts", "src/vite-env.d.ts"],
    },
  },
});
