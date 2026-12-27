import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Mic, ShieldAlert, Square, Trash2, Upload } from "lucide-react";
import { uploadIdeMediaInputApi } from "@/adapters/ide-timeline-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { formatDurationSec } from "@/domain/artifacts";
import { formatBytes } from "@/domain/ide";
import type { IdeMediaInputAsset, IdeMediaInputCapabilities } from "@/domain/timeline";
import { WaveformCanvas } from "./WaveformCanvas";

function pickRecorderMime(): string {
  if (typeof MediaRecorder === "undefined" || typeof MediaRecorder.isTypeSupported !== "function") {
    return "";
  }
  for (const cand of ["audio/webm;codecs=opus", "audio/webm", "audio/ogg;codecs=opus", "audio/mp4"]) {
    if (MediaRecorder.isTypeSupported(cand)) return cand;
  }
  return "";
}

export function VoiceRecorderPanel({
  projectId,
  capabilities,
  acceptedAsset,
  onAccepted,
}: {
  projectId: string;
  capabilities: IdeMediaInputCapabilities;
  acceptedAsset: IdeMediaInputAsset | null;
  onAccepted: (asset: IdeMediaInputAsset) => void;
}) {
  const [recording, setRecording] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [draftBlob, setDraftBlob] = useState<Blob | null>(null);
  const [draftUrl, setDraftUrl] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [errMsg, setErrMsg] = useState("");
  const [audioTime, setAudioTime] = useState(0);

  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<Blob[]>([]);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const audioRef = useRef<HTMLAudioElement | null>(null);

  const teardownMic = useCallback(() => {
    if (timerRef.current) {
      clearInterval(timerRef.current);
      timerRef.current = null;
    }
    if (recorderRef.current && recorderRef.current.state !== "inactive") {
      try {
        recorderRef.current.stop();
      } catch {
        // ignore inactive stop
      }
    }
    recorderRef.current = null;
    if (streamRef.current) {
      streamRef.current.getTracks().forEach((t) => t.stop());
      streamRef.current = null;
    }
    setRecording(false);
  }, []);

  useEffect(() => {
    return () => {
      teardownMic();
    };
  }, [teardownMic, projectId]);

  useEffect(() => {
    return () => {
      if (draftUrl) URL.revokeObjectURL(draftUrl);
    };
  }, [draftUrl]);

  const startRecording = async () => {
    setErrMsg("");
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      setErrMsg("Browser MediaRecorder / getUserMedia is unavailable in this environment.");
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: false });
      streamRef.current = stream;
      const mimeType = pickRecorderMime();
      const rec = mimeType ? new MediaRecorder(stream, { mimeType }) : new MediaRecorder(stream);
      recorderRef.current = rec;
      chunksRef.current = [];
      setElapsedSec(0);

      rec.ondataavailable = (ev) => {
        if (ev.data && ev.data.size > 0) chunksRef.current.push(ev.data);
      };
      rec.onstop = () => {
        const type = rec.mimeType || mimeType || "audio/webm";
        const blob = new Blob(chunksRef.current, { type });
        if (blob.size > 0) {
          setDraftBlob(blob);
          setDraftUrl((prev) => {
            if (prev) URL.revokeObjectURL(prev);
            return URL.createObjectURL(blob);
          });
        }
        stream.getTracks().forEach((t) => t.stop());
        streamRef.current = null;
        if (timerRef.current) {
          clearInterval(timerRef.current);
          timerRef.current = null;
        }
        setRecording(false);
      };
      rec.onerror = () => {
        setErrMsg("Microphone recording was interrupted.");
        teardownMic();
      };

      rec.start(250);
      setRecording(true);
      timerRef.current = setInterval(() => setElapsedSec((s) => s + 1), 1000);
    } catch (err) {
      teardownMic();
      setErrMsg(err instanceof Error ? err.message : "Microphone permission denied or device unavailable.");
    }
  };

  const stopRecording = () => {
    if (recorderRef.current && recorderRef.current.state !== "inactive") {
      recorderRef.current.stop();
    } else {
      teardownMic();
    }
  };

  const discardDraft = () => {
    setDraftBlob(null);
    setDraftUrl((prev) => {
      if (prev) URL.revokeObjectURL(prev);
      return null;
    });
  };

  const confirmUpload = async (blob: Blob, filename: string) => {
    setUploading(true);
    setErrMsg("");
    const res = await uploadIdeMediaInputApi(projectId, blob, filename);
    setUploading(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    discardDraft();
    onAccepted(res.data);
  };

  return (
    <div className="space-y-2.5 rounded border border-border bg-card/40 p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Mic className="size-3.5" />
          <span className="font-semibold">Creator Voice-Over Recording &amp; Import</span>
          {recording && <Badge variant="destructive">REC {formatDurationSec(elapsedSec)}</Badge>}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {!recording ? (
            <Button type="button" size="xs" disabled={uploading} onClick={() => void startRecording()}>
              <Mic className="size-3" /> Record Voice
            </Button>
          ) : (
            <Button type="button" size="xs" variant="destructive" onClick={stopRecording}>
              <Square className="size-3" /> Stop Recording
            </Button>
          )}
          <label className="inline-flex cursor-pointer items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent">
            <Upload className="size-3" /> Import Audio
            <input
              type="file"
              accept="audio/*,.wav,.mp3,.ogg,.webm,.m4a"
              className="sr-only"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = "";
                if (file) void confirmUpload(file, file.name);
              }}
            />
          </label>
        </div>
      </div>

      {errMsg && (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-destructive">
          {errMsg}
        </div>
      )}

      {draftUrl && draftBlob && (
        <div className="space-y-2 rounded border border-primary/40 bg-muted/20 p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium">Audition Recording ({formatBytes(draftBlob.size)})</span>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                size="xs"
                disabled={uploading}
                onClick={() => void confirmUpload(draftBlob, "creator-voiceover.webm")}
              >
                <Check className="size-3" /> {uploading ? "Validating..." : "Accept & Save"}
              </Button>
              <Button type="button" size="xs" variant="ghost" disabled={uploading} onClick={discardDraft}>
                <Trash2 className="size-3" /> Discard
              </Button>
            </div>
          </div>
          <audio controls src={draftUrl} className="w-full" />
        </div>
      )}

      {acceptedAsset && (
        <div className="space-y-2 rounded border border-border bg-background/60 p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[11px] text-muted-foreground">
            <span>
              Accepted: <strong className="text-foreground">{acceptedAsset.filename}</strong> ·{" "}
              {formatDurationSec(acceptedAsset.durationSec)} ({acceptedAsset.durationSec.toFixed(2)}s) ·{" "}
              {acceptedAsset.codec || acceptedAsset.mediaType} · {formatBytes(acceptedAsset.sizeBytes)}
            </span>
          </div>
          <WaveformCanvas
            audioUrl={acceptedAsset.contentUrl}
            durationSec={acceptedAsset.durationSec}
            currentTime={audioTime}
            onSeek={(sec) => {
              if (audioRef.current) {
                audioRef.current.currentTime = sec;
                setAudioTime(sec);
              }
            }}
          />
          <audio
            ref={audioRef}
            controls
            preload="metadata"
            src={acceptedAsset.contentUrl}
            onTimeUpdate={(e) => setAudioTime(e.currentTarget.currentTime)}
            className="w-full"
          />
        </div>
      )}

      <div className="grid gap-1.5 text-[11px] text-muted-foreground md:grid-cols-2">
        <div className="flex items-center gap-1.5 rounded border border-border/70 px-2 py-1">
          <ShieldAlert className="size-3.5 shrink-0 text-amber-600" />
          <span>
            Auto-Alignment:{" "}
            {capabilities.forcedAlignment.supported
              ? `${capabilities.forcedAlignment.engine} ready`
              : capabilities.forcedAlignment.reason}
          </span>
        </div>
        <div className="flex items-center gap-1.5 rounded border border-border/70 px-2 py-1">
          <ShieldAlert className="size-3.5 shrink-0 text-amber-600" />
          <span>
            Local TTS:{" "}
            {capabilities.tts.supported ? `${capabilities.tts.engine} ready` : capabilities.tts.reason}
          </span>
        </div>
      </div>
    </div>
  );
}
