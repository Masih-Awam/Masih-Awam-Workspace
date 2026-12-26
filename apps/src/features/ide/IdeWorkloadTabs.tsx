import { useCallback, useEffect, useState } from "react";
import { ExternalLink, Film, Play, ShieldAlert, Square } from "lucide-react";
import {
  cancelIdeMediaApi,
  getIdeMediaApi,
  getIdeOpenApiApi,
  inspectIdeSqlApi,
  migrateIdeSqlApi,
  renderIdeMediaApi,
  requestIdePreviewApi,
  verifyIdeOpenApiApi,
} from "@/adapters/ide-workloads-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type {
  IdeMediaRenderRecord,
  IdeMediaSpec,
  IdeOpenAPIInspection,
  IdeSQLInspection,
} from "@/domain/ide";

export function IdeApiTab({ projectId }: { projectId: string }) {
  const [info, setInfo] = useState<IdeOpenAPIInspection | null>(null);
  const [loading, setLoading] = useState(true);
  const [path, setPath] = useState("/health");
  const [respText, setRespText] = useState("");
  const [contractResults, setContractResults] = useState<Array<{ path: string; method: string; statusCode: number; passed: boolean; detail?: string }>>([]);
  const [errMsg, setErrMsg] = useState("");

  const loadApi = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErrMsg("");
    const res = await getIdeOpenApiApi(projectId, signal);
    if (signal?.aborted) return;
    setLoading(false);
    if (res.ok) setInfo(res.data);
    else setErrMsg(res.message);
  }, [projectId]);

  useEffect(() => {
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadApi(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [loadApi]);

  const sendPreviewReq = async () => {
    setErrMsg("");
    const res = await requestIdePreviewApi(projectId, "GET", path);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    setRespText(`HTTP ${res.data.statusCode} (${res.data.contentType})\n${res.data.body}`);
  };

  if (loading && !info) {
    return <PanelListSkeleton rows={5} label="Loading OpenAPI specification..." />;
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">{info?.title || "OpenAPI 3.1.0 Specification"}</h2>
          <p className="text-muted-foreground">
            OpenAPI {info?.openapi || "3.1.0"} · {info?.operations.length ?? 0} endpoints · RFC 9457:{" "}
            {info?.hasRfc9457 ? "verified" : "none"}
          </p>
        </div>
        {info && (
          <div className="flex items-center gap-2">
            <Button
              type="button"
              size="xs"
              variant="secondary"
              onClick={() =>
                void verifyIdeOpenApiApi(projectId).then((r) => {
                  if (r.ok) setContractResults(r.data.results);
                  else setErrMsg(r.message);
                })
              }
            >
              Verify OpenAPI Contract
            </Button>
            <a
              href={info.docsUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded border border-border px-2 py-1 text-xs hover:bg-accent"
            >
              Open Offline API Fallback <ExternalLink className="size-3" />
            </a>
          </div>
        )}
      </div>
      {contractResults.length > 0 && (
        <div className="space-y-1 rounded border border-border bg-muted/20 p-2">
          {contractResults.map((r) => (
            <div key={`${r.method}-${r.path}`} className="flex items-center justify-between font-mono text-[11px]">
              <span>{r.method} {r.path}</span>
              <Badge variant={r.passed ? "secondary" : "destructive"}>{r.passed ? "PASS" : "FAIL"} · {r.detail}</Badge>
            </div>
          ))}
        </div>
      )}
      {info && (
        <div className="space-y-1">
          {info.operations.map((op) => (
            <div key={`${op.method}-${op.path}`} className="flex items-center justify-between rounded border border-border px-2.5 py-1.5">
              <div className="flex items-center gap-2 font-mono">
                <Badge variant="secondary">{op.method}</Badge>
                <span>{op.path}</span>
                {op.hasRfc9457 && <Badge variant="outline">RFC 9457</Badge>}
              </div>
              <span className="text-muted-foreground">{op.summary}</span>
            </div>
          ))}
        </div>
      )}
      <div className="space-y-1.5 border-t border-border pt-3">
        <p className="font-medium">Preview-Only API Request (Isolated Unix Socket)</p>
        <div className="flex gap-2">
          <Input className="h-7 font-mono text-xs" value={path} onChange={(e) => setPath(e.target.value)} />
          <Button type="button" size="xs" onClick={() => void sendPreviewReq()}>
            Send GET
          </Button>
        </div>
        {errMsg && (
          <div role="alert" className="flex items-center justify-between gap-2 text-destructive">
            <span>{errMsg}</span>
            <Button type="button" size="xs" variant="ghost" onClick={() => void loadApi()}>
              Retry
            </Button>
          </div>
        )}
        {respText && (
          <pre className="max-h-44 overflow-auto rounded border border-border bg-muted/40 p-2 font-mono text-[11px]">
            {respText}
          </pre>
        )}
      </div>
    </div>
  );
}

export function IdeSqlTab({ projectId }: { projectId: string }) {
  const [data, setData] = useState<IdeSQLInspection | null>(null);
  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState("");
  const [migrateMsg, setMigrateMsg] = useState("");

  const loadSql = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErrMsg("");
    const res = await inspectIdeSqlApi(projectId, signal);
    if (signal?.aborted) return;
    setLoading(false);
    if (res.ok) setData(res.data);
    else setErrMsg(res.message);
  }, [projectId]);

  useEffect(() => {
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadSql(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [loadSql]);

  const handleMigrateClick = async () => {
    const res = await migrateIdeSqlApi(projectId);
    if (!res.ok) setMigrateMsg(res.message);
  };

  if (loading && !data) {
    return <PanelListSkeleton rows={4} label="Inspecting SQL schema and migrations..." />;
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 text-xs">
      {errMsg && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-destructive">
          <span>{errMsg}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => void loadSql()}>
            Retry
          </Button>
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-amber-500/40 bg-amber-500/10 p-2.5">
        <div className="flex items-center gap-2">
          <ShieldAlert className="size-4 text-amber-600" />
          <span>{data?.mutationPolicy || "Raw SQL migration execution is BLOCKED by AGENTS.md §6."}</span>
        </div>
        <Button type="button" size="xs" variant="outline" onClick={() => void handleMigrateClick()}>
          Verify Mutation Gate
        </Button>
      </div>
      {migrateMsg && <p className="text-destructive">{migrateMsg}</p>}

      <div>
        <h3 className="mb-1 font-semibold">Static Schema Hints &amp; ERD ({data?.tables.length ?? 0})</h3>
        {data?.sourceHintNote && <p className="mb-1.5 text-[11px] text-muted-foreground">{data.sourceHintNote}</p>}
        <div className="grid gap-2 md:grid-cols-2">
          {data?.tables.map((t) => (
            <div key={t.name} className="rounded border border-border p-2.5">
              <div className="mb-1 flex items-center justify-between font-mono font-medium">
                <span>{t.name}</span>
                <span className="text-[10px] text-muted-foreground">{t.source}</span>
              </div>
              {t.columns.map((c) => (
                <div key={c.name} className="flex justify-between font-mono text-[11px] text-muted-foreground">
                  <span>
                    {c.name} {c.primaryKey ? "(PK)" : ""}
                  </span>
                  <span>
                    {c.type} {c.references ? `→ ${c.references}` : ""}
                  </span>
                </div>
              ))}
            </div>
          ))}
        </div>
      </div>

      {data && data.migrations.length > 0 && (
        <div>
          <h3 className="mb-1.5 font-semibold">Migration Plan Metadata</h3>
          {data.migrations.map((m) => (
            <div key={m.path} className="rounded border border-border p-2 font-mono text-[11px]">
              <div>{m.path}</div>
              <div className="text-muted-foreground">sha256: {m.sha256.slice(0, 16)}… · {m.statements.join(", ")}</div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function IdeMediaTab({ projectId }: { projectId: string }) {
  const [spec, setSpec] = useState<IdeMediaSpec | null>(null);
  const [renders, setRenders] = useState<IdeMediaRenderRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [errMsg, setErrMsg] = useState("");

  const loadMedia = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErrMsg("");
    const res = await getIdeMediaApi(projectId, signal);
    if (signal?.aborted) return;
    setLoading(false);
    if (res.ok) {
      setSpec(res.data.spec);
      setRenders(res.data.renders);
    } else {
      setErrMsg(res.message);
    }
  }, [projectId]);

  useEffect(() => {
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadMedia(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [loadMedia]);

  if (loading && !spec && renders.length === 0) {
    return <PanelListSkeleton rows={4} label="Loading media renders..." />;
  }

  const handleRender = async () => {
    setBusy(true);
    setErrMsg("");
    const res = await renderIdeMediaApi(projectId);
    setBusy(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    const refreshed = await getIdeMediaApi(projectId);
    if (refreshed.ok) {
      setSpec(refreshed.data.spec);
      setRenders(refreshed.data.renders);
    }
  };

  const latest = renders[0] ?? null;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold">
            <Film className="size-4" /> {spec?.title || "Engine-Neutral Media"}
          </h2>
          {spec && (
            <p className="text-muted-foreground">
              Engine: {spec.engine} · {spec.width}x{spec.height} @ {spec.fps}fps ({spec.durationSec}s)
            </p>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <Button type="button" size="xs" disabled={busy} onClick={() => void handleRender()}>
            <Play className="size-3" /> Render Media (Sandbox FFmpeg)
          </Button>
          {latest?.status === "running" && (
            <Button type="button" size="xs" variant="destructive" onClick={() => void cancelIdeMediaApi(projectId, latest.id)}>
              <Square className="size-3" /> Cancel
            </Button>
          )}
        </div>
      </div>
      {errMsg && <p className="text-destructive">{errMsg}</p>}
      {latest?.status === "succeeded" && latest.artifactUrl && (
        <div className="space-y-2 rounded border border-border p-3">
          <video controls src={latest.artifactUrl} className="max-h-72 w-full rounded bg-black" />
          <div className="flex flex-wrap gap-2 font-mono text-[11px] text-muted-foreground">
            <Badge variant="secondary">{latest.provenance}</Badge>
            <span>codec: {latest.codec}</span>
            <span>{latest.width}x{latest.height}</span>
            <span>{latest.durationSec}</span>
            <span>sha256: {latest.sha256?.slice(0, 12)}…</span>
          </div>
        </div>
      )}
    </div>
  );
}
