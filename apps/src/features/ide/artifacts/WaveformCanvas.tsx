import { useEffect, useRef, useState } from "react";
import { Skeleton } from "@/components/ui/skeleton";

export function WaveformCanvas({
  audioUrl,
  durationSec,
  currentTime,
  onSeek,
}: {
  audioUrl: string;
  durationSec: number;
  currentTime: number;
  onSeek?: (sec: number) => void;
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [peaks, setPeaks] = useState<number[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState<string | null>(null);

  useEffect(() => {
    const ac = new AbortController();
    let audioCtx: AudioContext | null = null;
    setLoading(true);
    setErrMsg(null);
    setPeaks(null);

    void fetch(audioUrl, { signal: ac.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.arrayBuffer();
      })
      .then(async (buf) => {
        if (ac.signal.aborted) return;
        const Ctor = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
        if (!Ctor) throw new Error("Web Audio API unavailable");
        audioCtx = new Ctor();
        const decoded = await audioCtx.decodeAudioData(buf);
        const ch = decoded.getChannelData(0);
        const bars = 120;
        const step = Math.max(1, Math.floor(ch.length / bars));
        const out: number[] = [];
        for (let i = 0; i < bars; i++) {
          let max = 0;
          const start = i * step;
          for (let j = 0; j < step && start + j < ch.length; j++) {
            const v = Math.abs(ch[start + j]);
            if (v > max) max = v;
          }
          out.push(max);
        }
        if (!ac.signal.aborted) {
          setPeaks(out);
          setLoading(false);
        }
      })
      .catch((err) => {
        if (!ac.signal.aborted) {
          setErrMsg(err instanceof Error ? err.message : "Waveform decode failed");
          setLoading(false);
        }
      })
      .finally(() => {
        if (audioCtx && audioCtx.state !== "closed") {
          void audioCtx.close();
        }
      });

    return () => {
      ac.abort();
    };
  }, [audioUrl]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !peaks) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const w = canvas.width;
    const h = canvas.height;
    ctx.clearRect(0, 0, w, h);

    const barW = w / peaks.length;
    const progress = durationSec > 0 ? Math.min(1, Math.max(0, currentTime / durationSec)) : 0;

    peaks.forEach((p, i) => {
      const barH = Math.max(2, p * (h - 8));
      const x = i * barW;
      const y = (h - barH) / 2;
      ctx.fillStyle = i / peaks.length <= progress ? "#38bdf8" : "#64748b";
      ctx.fillRect(x + 0.5, y, Math.max(1, barW - 1), barH);
    });
  }, [peaks, currentTime, durationSec]);

  if (errMsg) {
    return (
      <div role="status" className="rounded border border-border bg-muted/20 px-2.5 py-2 text-[11px] text-muted-foreground">
        Waveform unavailable ({errMsg})
      </div>
    );
  }
  if (loading) {
    return <Skeleton className="h-14 w-full rounded border border-border" aria-label="Decoding audio waveform" />;
  }

  return (
    <canvas
      ref={canvasRef}
      width={600}
      height={56}
      aria-label="Voice-over audio waveform"
      className="h-14 w-full cursor-pointer rounded border border-border bg-slate-950/80"
      onClick={(e) => {
        if (!onSeek || durationSec <= 0) return;
        const rect = e.currentTarget.getBoundingClientRect();
        const ratio = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width));
        onSeek(Number((ratio * durationSec).toFixed(2)));
      }}
    />
  );
}
