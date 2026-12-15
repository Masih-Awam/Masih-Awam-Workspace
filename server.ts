import path from "node:path";
import express from "express";
import { createServer as createViteServer } from "vite";
import { createApiRouter } from "./server/routes.ts";

const PORT = Number(process.env.DEFAULT_APP_PORT) || 3000;
const HOST = "0.0.0.0";
const appsRoot = path.resolve(import.meta.dirname, "apps");
const appsDist = path.join(appsRoot, "dist");

async function main() {
  const app = express();
  app.disable("x-powered-by");

  app.get("/healthz", (_req, res) => {
    res.type("text/plain").send("ok");
  });

  app.use("/api/v1", createApiRouter());

  if (process.env.NODE_ENV === "production") {
    app.use(express.static(appsDist));
    app.get("*", (req, res, next) => {
      if (req.path.startsWith("/api/") || path.extname(req.path) !== "") {
        next();
        return;
      }
      res.sendFile(path.join(appsDist, "index.html"));
    });
  } else {
    const vite = await createViteServer({
      root: appsRoot,
      configFile: path.join(appsRoot, "vite.config.ts"),
      server: { middlewareMode: true, allowedHosts: true },
      appType: "spa",
    });
    app.use(vite.middlewares);
  }

  app.listen(PORT, HOST, () => {
    console.log(`Masih Awam Workspace listening on http://${HOST}:${PORT}`);
  });
}

void main();
