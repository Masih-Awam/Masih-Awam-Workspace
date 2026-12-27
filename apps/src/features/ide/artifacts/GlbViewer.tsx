import { useEffect, useRef, useState } from "react";
import { AlertTriangle, Box, Download, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { IdeArtifactRecord } from "@/domain/artifacts";

const MAX_VERTICES = 100_000;
const MAX_TRIANGLES = 100_000;

interface ParsedPrimitive {
  positions: Float32Array;
  indices: Uint32Array | null;
  triangles: number;
}

interface ParsedScene {
  primitives: ParsedPrimitive[];
  totalTriangles: number;
  warning: string | null;
}

function parseGlbOrGltf(buf: ArrayBuffer, mediaType: string): ParsedScene {
  const bytes = new Uint8Array(buf);
  let jsonText = "";
  let binChunk: Uint8Array | null = null;

  if (mediaType === "model/gltf-binary" || (bytes.length >= 12 && bytes[0] === 0x67 && bytes[1] === 0x6c)) {
    const dv = new DataView(buf);
    if (dv.getUint32(0, true) !== 0x46546c67 || dv.getUint32(4, true) !== 2) {
      throw new Error("Invalid GLB v2 header");
    }
    let offset = 12;
    while (offset + 8 <= bytes.length) {
      const chunkLen = dv.getUint32(offset, true);
      const chunkType = dv.getUint32(offset + 4, true);
      offset += 8;
      if (offset + chunkLen > bytes.length) break;
      if (chunkType === 0x4e4f534a) {
        jsonText = new TextDecoder().decode(bytes.subarray(offset, offset + chunkLen));
      } else if (chunkType === 0x004e4942) {
        binChunk = bytes.subarray(offset, offset + chunkLen);
      }
      offset += chunkLen;
    }
  } else {
    jsonText = new TextDecoder().decode(bytes);
  }

  const doc = JSON.parse(jsonText) as {
    extensionsRequired?: string[];
    buffers?: Array<{ uri?: string; byteLength: number }>;
    bufferViews?: Array<{ buffer: number; byteOffset?: number; byteLength: number }>;
    accessors?: Array<{ bufferView?: number; byteOffset?: number; componentType: number; count: number; type: string }>;
    meshes?: Array<{ primitives?: Array<{ attributes?: { POSITION?: number }; indices?: number; mode?: number }> }>;
  };

  if (doc.extensionsRequired && doc.extensionsRequired.length > 0) {
    throw new Error(`Unsupported required glTF extensions: ${doc.extensionsRequired.join(", ")}`);
  }

  const resolveBuffer = (idx: number): Uint8Array => {
    const uri = doc.buffers?.[idx]?.uri;
    if (!uri) {
      if (idx === 0 && binChunk) return binChunk;
      throw new Error("Missing embedded GLB binary buffer");
    }
    if (!uri.startsWith("data:")) {
      throw new Error("External glTF buffer URI blocked");
    }
    const comma = uri.indexOf(",");
    const b64 = atob(uri.slice(comma + 1));
    const out = new Uint8Array(b64.length);
    for (let i = 0; i < b64.length; i++) out[i] = b64.charCodeAt(i);
    return out;
  };

  const primitives: ParsedPrimitive[] = [];
  let totalVertices = 0;
  let totalTriangles = 0;
  let warning: string | null = null;

  for (const mesh of doc.meshes ?? []) {
    for (const prim of mesh.primitives ?? []) {
      const posIdx = prim.attributes?.POSITION;
      if (typeof posIdx !== "number" || !doc.accessors?.[posIdx]) continue;
      const posAcc = doc.accessors[posIdx];
      if (posAcc.type !== "VEC3" || posAcc.componentType !== 5126 || posAcc.count <= 0) {
        warning = "Skipped non-VEC3/non-float32 primitive in wireframe preview.";
        continue;
      }
      if (totalVertices + posAcc.count > MAX_VERTICES) {
        warning = `Wireframe preview capped at ${MAX_VERTICES.toLocaleString()} vertices.`;
        break;
      }
      const posView = doc.bufferViews?.[posAcc.bufferView ?? -1];
      if (!posView) throw new Error("Missing POSITION bufferView");
      const posBuf = resolveBuffer(posView.buffer);
      const posStart = (posView.byteOffset ?? 0) + (posAcc.byteOffset ?? 0);
      const posNeedBytes = posAcc.count * 12;
      if (posStart < 0 || posStart + posNeedBytes > posBuf.byteLength) {
        throw new Error("POSITION accessor exceeds buffer bounds");
      }

      const positions = new Float32Array(posAcc.count * 3);
      const posDv = new DataView(posBuf.buffer, posBuf.byteOffset + posStart, posNeedBytes);
      for (let i = 0; i < posAcc.count * 3; i++) {
        positions[i] = posDv.getFloat32(i * 4, true);
      }
      totalVertices += posAcc.count;

      let indices: Uint32Array | null = null;
      if (typeof prim.indices === "number" && doc.accessors?.[prim.indices]) {
        const idxAcc = doc.accessors[prim.indices];
        const idxView = doc.bufferViews?.[idxAcc.bufferView ?? -1];
        if (idxView) {
          const idxBuf = resolveBuffer(idxView.buffer);
          const idxStart = (idxView.byteOffset ?? 0) + (idxAcc.byteOffset ?? 0);
          const elemBytes = idxAcc.componentType === 5123 ? 2 : idxAcc.componentType === 5125 ? 4 : 1;
          if (idxStart < 0 || idxStart + idxAcc.count * elemBytes > idxBuf.byteLength) {
            throw new Error("Index accessor exceeds buffer bounds");
          }
          indices = new Uint32Array(idxAcc.count);
          const dv = new DataView(idxBuf.buffer, idxBuf.byteOffset + idxStart);
          for (let i = 0; i < idxAcc.count; i++) {
            const v =
              idxAcc.componentType === 5123
                ? dv.getUint16(i * 2, true)
                : idxAcc.componentType === 5125
                  ? dv.getUint32(i * 4, true)
                  : idxBuf[idxStart + i];
            if (v >= posAcc.count) throw new Error("Index out of vertex bounds");
            indices[i] = v;
          }
        }
      }

      const tris = indices ? Math.floor(indices.length / 3) : Math.floor(posAcc.count / 3);
      if (totalTriangles + tris > MAX_TRIANGLES) {
        warning = `Wireframe preview capped at ${MAX_TRIANGLES.toLocaleString()} triangles.`;
        break;
      }
      totalTriangles += tris;
      primitives.push({ positions, indices, triangles: tris });
    }
  }

  if (primitives.length === 0) {
    throw new Error("No renderable triangle primitives found in glTF/GLB");
  }
  return { primitives, totalTriangles, warning };
}

export function GlbViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [scene, setScene] = useState<ParsedScene | null>(null);
  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState<string | null>(null);
  const [yaw, setYaw] = useState(0.6);
  const [pitch, setPitch] = useState(0.35);
  const [zoom, setZoom] = useState(1.2);
  const draggingRef = useRef<{ x: number; y: number } | null>(null);

  useEffect(() => {
    if (!artifact.contentUrl) return;
    const ac = new AbortController();
    setLoading(true);
    setErrMsg(null);
    setScene(null);
    void fetch(artifact.contentUrl, { signal: ac.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.arrayBuffer();
      })
      .then((buf) => {
        if (!ac.signal.aborted) {
          setScene(parseGlbOrGltf(buf, artifact.mediaType));
          setLoading(false);
        }
      })
      .catch((err) => {
        if (!ac.signal.aborted) {
          setErrMsg(err instanceof Error ? err.message : "Failed to load 3D model");
          setLoading(false);
        }
      });
    return () => ac.abort();
  }, [artifact.contentUrl, artifact.mediaType]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !scene) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const w = canvas.width;
    const h = canvas.height;
    ctx.clearRect(0, 0, w, h);

    let maxAbs = 0.001;
    for (const p of scene.primitives) {
      for (let i = 0; i < p.positions.length; i++) {
        const a = Math.abs(p.positions[i]);
        if (a > maxAbs) maxAbs = a;
      }
    }
    const scale = (Math.min(w, h) * 0.34 * zoom) / maxAbs;
    const cy = Math.cos(yaw);
    const sy = Math.sin(yaw);
    const cp = Math.cos(pitch);
    const sp = Math.sin(pitch);

    ctx.strokeStyle = "#38bdf8";
    ctx.lineWidth = 1.25;
    ctx.beginPath();
    for (const p of scene.primitives) {
      const project = (idx: number): [number, number] => {
        const x = p.positions[idx * 3];
        const y = p.positions[idx * 3 + 1];
        const z = p.positions[idx * 3 + 2];
        const rx = x * cy - z * sy;
        const rz = x * sy + z * cy;
        const ry = y * cp - rz * sp;
        return [w / 2 + rx * scale, h / 2 - ry * scale];
      };
      for (let t = 0; t < p.triangles; t++) {
        const i0 = p.indices ? p.indices[t * 3] : t * 3;
        const i1 = p.indices ? p.indices[t * 3 + 1] : t * 3 + 1;
        const i2 = p.indices ? p.indices[t * 3 + 2] : t * 3 + 2;
        const [x0, y0] = project(i0);
        const [x1, y1] = project(i1);
        const [x2, y2] = project(i2);
        ctx.moveTo(x0, y0);
        ctx.lineTo(x1, y1);
        ctx.lineTo(x2, y2);
        ctx.lineTo(x0, y0);
      }
    }
    ctx.stroke();
  }, [scene, yaw, pitch, zoom]);

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card/60 px-2.5 py-1.5 text-xs">
        <span className="flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
          <Box className="size-3.5" />
          {artifact.mediaType}
          {typeof artifact.metadata.meshCount === "number" ? ` · ${artifact.metadata.meshCount} mesh` : ""}
          {typeof artifact.metadata.nodeCount === "number" ? ` · ${artifact.metadata.nodeCount} nodes` : ""}
          {scene ? ` · ${scene.totalTriangles} tris` : ""}
        </span>
        <div className="flex items-center gap-1">
          <Button type="button" size="xs" variant="ghost" onClick={() => setZoom((z) => Math.max(0.4, z - 0.2))}>-</Button>
          <Button type="button" size="xs" variant="ghost" onClick={() => setZoom((z) => Math.min(3, z + 0.2))}>+</Button>
          <Button type="button" size="xs" variant="ghost" onClick={() => { setYaw(0.6); setPitch(0.35); setZoom(1.2); }}>
            <RotateCcw className="size-3" /> Reset
          </Button>
          {artifact.downloadUrl && (
            <a href={artifact.downloadUrl} download={artifact.filename} className="inline-flex items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent">
              <Download className="size-3" /> Download
            </a>
          )}
        </div>
      </div>

      <div role="note" className="rounded border border-border bg-muted/30 px-2.5 py-1 text-[11px] text-muted-foreground">
        Wireframe geometry preview only — materials, textures, lighting, skinning, and animations are not rendered.
      </div>

      {scene?.warning && (
        <div role="status" className="flex items-center gap-1.5 rounded border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-800 dark:text-amber-300">
          <AlertTriangle className="size-3.5 shrink-0" />
          <span>{scene.warning}</span>
        </div>
      )}

      {errMsg ? (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive">
          {errMsg}
        </div>
      ) : loading ? (
        <Skeleton className="h-72 w-full rounded border border-border" aria-label="Loading 3D wireframe preview" />
      ) : (
        <canvas
          ref={canvasRef}
          width={640}
          height={320}
          tabIndex={0}
          aria-label={`Interactive 3D wireframe preview for ${artifact.filename}. Drag or use arrow keys to orbit.`}
          className="h-72 w-full cursor-grab rounded border border-border bg-slate-950 focus:outline-none focus:ring-2 focus:ring-ring"
          onPointerDown={(e) => { draggingRef.current = { x: e.clientX, y: e.clientY }; }}
          onPointerMove={(e) => {
            if (!draggingRef.current) return;
            const dx = e.clientX - draggingRef.current.x;
            const dy = e.clientY - draggingRef.current.y;
            draggingRef.current = { x: e.clientX, y: e.clientY };
            setYaw((v) => v + dx * 0.01);
            setPitch((v) => Math.max(-1.4, Math.min(1.4, v + dy * 0.01)));
          }}
          onPointerUp={() => { draggingRef.current = null; }}
          onPointerLeave={() => { draggingRef.current = null; }}
          onKeyDown={(e) => {
            if (e.key === "ArrowLeft") setYaw((v) => v - 0.15);
            else if (e.key === "ArrowRight") setYaw((v) => v + 0.15);
            else if (e.key === "ArrowUp") setPitch((v) => Math.min(1.4, v + 0.15));
            else if (e.key === "ArrowDown") setPitch((v) => Math.max(-1.4, v - 0.15));
          }}
        />
      )}
    </div>
  );
}
