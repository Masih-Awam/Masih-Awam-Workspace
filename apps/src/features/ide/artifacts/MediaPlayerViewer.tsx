import { useEffect, useMemo, useRef, useState } from "react";
import { Download, Maximize2, Pause, Play, Volume2, VolumeX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { formatDurationSec, type IdeArtifactRecord } from "@/domain/artifacts";

function checkMediaPlayability(mediaType: string, metadata: IdeArtifactRecord["metadata"], isVideo: boolean): string | null {
  if (typeof document === "undefined") return null;
  const el = document.createElement(isVideo ? "video" : "audio");
  if (typeof el.canPlayType !== "function") return null;
  const codecs: string[] = [];
  if (isVideo && metadata.videoCodec === "h264") codecs.push("avc1.42E01E");
  if (isVideo && metadata.videoCodec === "vp9") codecs.push("vp9");
  if (isVideo && metadata.videoCodec === "vp8") codecs.push("vp8");
  if (metadata.audioCodec === "aac") codecs.push("mp4a.40.2");
  if (metadata.audioCodec === "opus") codecs.push("opus");
  if (metadata.audioCodec === "mp3") codecs.push("mp3");
  const fullMime = codecs.length > 0 ? `${mediaType}; codecs="${codecs.join(", ")}"` : mediaType;
  const support = el.canPlayType(fullMime) || el.canPlayType(mediaType);
  if (support === "") {
    return `Browser reports unsupported codec or container (${fullMime}). Download the file to inspect locally.`;
  }
  return null;
}

export function MediaPlayerViewer({
  artifact,
  subtitleTracks = [],
}: {
  artifact: IdeArtifactRecord;
  subtitleTracks?: IdeArtifactRecord[];
}) {
  const isVideo = artifact.viewerKind === "video";
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(false);
  const [volume, setVolume] = useState(1);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(artifact.metadata.durationSec ?? 0);
  const [decodeErr, setDecodeErr] = useState<string | null>(null);

  const codecWarning = useMemo(
    () => checkMediaPlayability(artifact.mediaType, artifact.metadata, isVideo),
    [artifact.mediaType, artifact.metadata, isVideo],
  );

  useEffect(() => {
    setPlaying(false);
    setCurrentTime(0);
    setDuration(artifact.metadata.durationSec ?? 0);
    setDecodeErr(null);
  }, [artifact.id, artifact.metadata.durationSec]);

  const mediaEl = isVideo ? videoRef.current : audioRef.current;

  const togglePlay = async () => {
    const el = isVideo ? videoRef.current : audioRef.current;
    if (!el) return;
    if (el.paused) {
      try {
        await el.play();
      } catch (err) {
        setDecodeErr(err instanceof Error ? err.message : "Playback failed in this browser.");
      }
    } else {
      el.pause();
    }
  };

  const handleSeek = (val: number) => {
    const el = isVideo ? videoRef.current : audioRef.current;
    if (!el) return;
    el.currentTime = val;
    setCurrentTime(val);
  };

  const toggleMute = () => {
    const el = isVideo ? videoRef.current : audioRef.current;
    if (!el) return;
    el.muted = !el.muted;
    setMuted(el.muted);
  };

  const handleVolume = (val: number) => {
    const el = isVideo ? videoRef.current : audioRef.current;
    if (!el) return;
    el.volume = val;
    el.muted = val === 0;
    setVolume(val);
    setMuted(val === 0);
  };

  const handleFullscreen = () => {
    const el = videoRef.current;
    if (el && typeof el.requestFullscreen === "function") {
      void el.requestFullscreen();
    }
  };

  if (!artifact.contentUrl) {
    return <p className="text-xs text-muted-foreground">Artifact content URL is unavailable.</p>;
  }

  return (
    <div className="space-y-2.5">
      {codecWarning && (
        <div role="status" className="rounded border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-700 dark:text-amber-300">
          {codecWarning}
        </div>
      )}
      {decodeErr && (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-xs text-destructive">
          {decodeErr}
        </div>
      )}

      {isVideo ? (
        <video
          ref={videoRef}
          key={artifact.id}
          src={artifact.contentUrl}
          preload="metadata"
          controls
          playsInline
          aria-label={`Video player for ${artifact.filename}`}
          className="max-h-[65vh] w-full rounded border border-border bg-black"
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
          onLoadedMetadata={(e) => {
            if (Number.isFinite(e.currentTarget.duration) && e.currentTarget.duration > 0) {
              setDuration(e.currentTarget.duration);
            }
          }}
          onError={() =>
            setDecodeErr(`Browser could not decode ${artifact.mediaType} (${artifact.metadata.videoCodec || "unknown codec"}).`)
          }
        >
          {subtitleTracks
            .filter((t) => t.contentUrl && t.mediaType.includes("text/vtt"))
            .map((t, idx) => (
              <track
                key={t.id}
                kind="subtitles"
                src={t.contentUrl}
                srcLang="id"
                label={t.label || t.filename}
                default={idx === 0}
              />
            ))}
        </video>
      ) : (
        <div className="rounded border border-border bg-muted/20 p-3">
          <audio
            ref={audioRef}
            key={artifact.id}
            src={artifact.contentUrl}
            preload="metadata"
            controls
            aria-label={`Audio player for ${artifact.filename}`}
            className="w-full"
            onPlay={() => setPlaying(true)}
            onPause={() => setPlaying(false)}
            onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
            onLoadedMetadata={(e) => {
              if (Number.isFinite(e.currentTarget.duration) && e.currentTarget.duration > 0) {
                setDuration(e.currentTarget.duration);
              }
            }}
            onError={() =>
              setDecodeErr(`Browser could not decode ${artifact.mediaType} (${artifact.metadata.audioCodec || "unknown codec"}).`)
            }
          />
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2 rounded border border-border bg-card/60 px-2.5 py-1.5 text-xs">
        <Button
          type="button"
          size="xs"
          variant="secondary"
          aria-label={playing ? "Pause" : "Play"}
          onClick={() => void togglePlay()}
        >
          {playing ? <Pause className="size-3" /> : <Play className="size-3" />}
          {playing ? "Pause" : "Play"}
        </Button>

        <input
          type="range"
          min={0}
          max={Math.max(duration, 0.1)}
          step={0.05}
          value={Math.min(currentTime, Math.max(duration, 0.1))}
          aria-label="Seek timeline"
          onChange={(e) => handleSeek(Number(e.target.value))}
          className="h-1.5 min-w-28 flex-1 accent-primary"
        />

        <span className="font-mono text-[11px] text-muted-foreground tabular-nums">
          {formatDurationSec(currentTime)} / {formatDurationSec(duration)}
        </span>

        <Button
          type="button"
          size="xs"
          variant="ghost"
          aria-label={muted ? "Unmute" : "Mute"}
          onClick={toggleMute}
        >
          {muted ? <VolumeX className="size-3.5" /> : <Volume2 className="size-3.5" />}
        </Button>

        <input
          type="range"
          min={0}
          max={1}
          step={0.05}
          value={muted ? 0 : volume}
          aria-label="Volume"
          onChange={(e) => handleVolume(Number(e.target.value))}
          className="h-1.5 w-16 accent-primary"
        />

        {isVideo && (
          <Button
            type="button"
            size="xs"
            variant="ghost"
            aria-label="Fullscreen video"
            disabled={!mediaEl}
            onClick={handleFullscreen}
          >
            <Maximize2 className="size-3.5" />
          </Button>
        )}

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
  );
}
