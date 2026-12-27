import { useEffect, useRef, useState } from "react";
import { Box, Download, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { IdeArtifactRecord } from "@/domain/artifacts";

interface ParsedMesh {
  positions: Float32Array;
  indices: Uint32Array | null;
  triangles: number;
}

function parseGlbOrGltf(buf: ArrayBuffer, mediaType: string): ParsedMesh {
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
    buffers?: Array<{ uri?: string; byteLength: number }>;
    bufferViews?: Array<{ buffer: number; byteOffset?: number; byteLength: number }>;
    accessors?: Array<{ bufferView?: number; byteOffset?: number; componentType: number; count: number; type: string }>;
    meshes?: Array<{ primitives?: Array<{ attributes?: { POSITION?: number }; indices?: number }> }>;
  };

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

  const prim = doc.meshes?.[0]?.primitives?.[0];
  const posIdx = prim?.attributes?.POSITION;
  if (typeof posIdx !== "number" || !doc.accessors?.[posIdx]) {
    throw new Error("No POSITION accessor found in mesh");
  }
  const posAcc = doc.accessors[posIdx];
  const posView = doc.bufferViews?.[posAcc.bufferView ?? -1];
  if (!posView) throw new Error("Missing POSITION bufferView");
  const posBuf = resolveBuffer(posView.buffer);
  const posStart = (posView.byteOffset ?? 0) + (posAcc.byteOffset ?? 0);
  const positions = new Float32Array(posAcc.count * 3);
  const posDv = new DataView(posBuf.buffer, posBuf.byteOffset + posStart, posAcc.count * 12);
  for (let i = 0; i < posAcc.count * 3; i++) {
    positions[i] = posDv.getFloat32(i * 4, true);
  }

  let indices: Uint32Array | null = null;
  if (typeof prim?.indices === "number" && doc.accessors?.[prim.indices]) {
    const idxAcc = doc.accessors[prim.indices];
    const idxView = doc.bufferViews?.[idxAcc.bufferView ?? -1];
    if (idxView) {
      const idxBuf = resolveBuffer(idxView.buffer);
      const idxStart = (idxView.byteOffset ?? 0) + (idxAcc.byteOffset ?? 0);
      indices = new Uint32Array(idxAcc.count);
      const dv = new DataView(idxBuf.buffer, idxBuf.byteOffset + idxStart);
      for (let i = 0; i < idxAcc.count; i++) {
        if (idxAcc.componentType === 5123) indices[i] = dv.getUint16(i * 2, true);
        else if (idxAcc.componentType === 5125) indices[i] = dv.getUint32(i * 4, true);
        else indices[i] = idxBuf[idxStart + i];
      }
    }
  }

  const triangles = indices ? Math.floor(indices.length / 3) : Math.floor(posAcc.count / 3);
  return { positions, indices, triangles };
}

export function GlbViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [mesh, setMesh] = useState<ParsedMesh | null>(null);
  const [errMsg, setErrMsg] = useState<string | null>(null);
  const [yaw, setYaw] = useState(0.6);
  const [pitch, setPitch] = useState(0.35);
  const [zoom, setZoom] = useState(1.2);
  const draggingRef = useRef<{ x: number; y: number } | null>(null);

  useEffect(() => {
    if (!artifact.contentUrl) return;
    const ac = new AbortController();
    setErrMsg(null);
    setMesh(null);
    void fetch(artifact.contentUrl, { signal: ac.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.arrayBuffer();
      })
      .then((buf) => {
        if (!ac.signal.aborted) {
          setMesh(parseGlbOrGltf(buf, artifact.mediaType));
        }
      })
      .catch((err) => {
        if (!ac.signal.aborted) {
          setErrMsg(err instanceof Error ? err.message : "Failed to load 3D model");
        }
      });
    return () => ac.abort();
  }, [artifact.contentUrl, artifact.mediaType]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !mesh) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const w = canvas.width;
    const h = canvas.height;
    ctx.clearRect(0, 0, w, h);

    let maxAbs = 0.001;
    for (let i = 0; i < mesh.positions.length; i++) {
      const a = Math.abs(mesh.positions[i]);
      if (a > maxAbs) maxAbs = a;
    }
    const scale = (Math.min(w, h) * 0.34 * zoom) / maxAbs;
    const cy = Math.cos(yaw);
    const sy = Math.sin(yaw);
    const cp = Math.cos(pitch);
    const sp = Math.sin(pitch);

    const project = (idx: number): [number, number] => {
      const x = mesh.positions[idx * 3];
      const y = mesh.positions[idx * 3 + 1];
      const z = mesh.positions[idx * 3 + 2];
      const rx = x * cy - z * sy;
      const rz = x * sy + z * cy;
      const ry = y * cp - rz * sp;
      return [w / 2 + rx * scale, h / 2 - ry * scale];
    };

    ctx.strokeStyle = "#38bdf8";
    ctx.lineWidth = 1.25;
    ctx.beginPath();
    const triCount = mesh.triangles;
    for (let t = 0; t < triCount; t++) {
      const i0 = mesh.indices ? mesh.indices[t * 3] : t * 3;
      const i1 = mesh.indices ? mesh.indices[t * 3 + 1] : t * 3 + 1;
      const i2 = mesh.indices ? mesh.indices[t * 3 + 2] : t * 3 + 2;
      const [x0, y0] = project(i0);
      const [x1, y1] = project(i1);
      const [x2, y2] = project(i2);
      ctx.moveTo(x0, y0);
      ctx.lineTo(x1, y1);
      ctx.lineTo(x2, y2);
      ctx.lineTo(x0, y0);
    }
    ctx.stroke();
  }, [mesh, yaw, pitch, zoom]);

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card/60 px-2.5 py-1.5 text-xs">
        <span className="flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
          <Box className="size-3.5" />
          {artifact.mediaType}
          {typeof artifact.metadata.meshCount === "number" ? ` · ${artifact.metadata.meshCount} mesh` : ""}
          {typeof artifact.metadata.nodeCount === "number" ? ` · ${artifact.metadata.nodeCount} nodes` : ""}
          {mesh ? ` · ${mesh.triangles} tris` : ""}
        </span>
        <div className="flex items-center gap-1">
          <Button type="button" size="xs" variant="ghost" onClick={() => setZoom((z) => Math.max(0.4, z - 0.2))}>
            -
          </Button>
          <Button type="button" size="xs" variant="ghost" onClick={() => setZoom((z) => Math.min(3, z + 0.2))}>
            +
          </Button>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={() => {
              setYaw(0.6);
              setPitch(0.35);
              setZoom(1.2);
            }}
          >
            <RotateCcw className="size-3" /> Reset
          </Button>
          {artifact.downloadUrl && (
            <a
              href={artifact.downloadUrl}
              download={artifact.filename}
              className="inline-flex items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent"
            >
              <Download className="size-3" /> Download
            </a>
          )}
        </div>
      </div>

      {errMsg ? (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive">
          {errMsg}
        </div>
      ) : (
        <canvas
          ref={canvasRef}
          width={640}
          height={320}
          tabIndex={0}
          aria-label={`Interactive 3D wireframe preview for ${artifact.filename}. Drag or use arrow keys to orbit.`}
          className="h-72 w-full cursor-grab rounded border border-border bg-slate-950 focus:outline-none focus:ring-2 focus:ring-ring"
          onPointerDown={(e) => {
            draggingRef.current = { x: e.clientX, y: e.clientY };
          }}
          onPointerMove={(e) => {
            if (!draggingRef.current) return;
            const dx = e.clientX - draggingRef.current.x;
            const dy = e.clientY - draggingRef.current.y;
            draggingRef.current = { x: e.clientX, y: e.clientY };
            setYaw((v) => v + dx * 0.01);
            setPitch((v) => Math.max(-1.4, Math.min(1.4, v + dy * 0.01)));
          }}
          onPointerUp={() => {
            draggingRef.current = null;
          }}
          onPointerLeave={() => {
            draggingRef.current = null;
          }}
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
