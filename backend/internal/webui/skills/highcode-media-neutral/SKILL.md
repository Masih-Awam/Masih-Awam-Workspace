---
name: highcode-media-neutral
description: Engine-neutral media, audio, subtitle, voice-over timeline, 3D, image, and document authoring guidance for High-Code projects using declared Makefile targets without forcing Remotion or a web server.
---

# Engine-Neutral Media & Artifact Guidance

Do **not** assume or force Remotion or a web server for generic High-Code media, motion graphics, audio, 3D, or document tasks.

## Supported Approaches

- **Frame sequences / FFmpeg CLI**: Procedural frame generation (Python, Node, Go, Rust) + deterministic FFmpeg encoding (`fps`, dimensions, codec, `+faststart`, `libmp3lame`).
- **Audio-Driven Timeline (`media.timeline.json`)**: Store editable narration text, stable cue IDs, scene boundaries, and accepted `voiceover.inputAssetId` references in `media.timeline.json`. When `make:<target>` runs, the broker stages the validated voice-over into `/workspace/.mawam-inputs/` and sets `MAWAM_TIMELINE_PATH` and `MAWAM_VOICEOVER_PATH` so the project's Makefile regenerates visuals and WebVTT captions to match the accepted spoken duration.
- **Native C/C++ / Rust**: Offscreen procedural rendering when the target toolchain is admitted in the sandbox.
- **Remotion**: Use only when the user or project explicitly requests Remotion.

## Declared Makefile Artifact Contract (`mawam.workspace.json`)

Declare bounded artifact targets in `mawam.workspace.json` under `artifacts.targets` and run them via `source_job_start` (`taskId: "make:<target>"`, `executionMode: "workspace_sandbox"`):

- Each target maps to a real `Makefile` target and lists bounded relative `outputs` (`path`, optional `label`, optional `optional: true`).
- The broker validates, hashes, inspects (`ffprobe`/`ffmpeg` decode for media, structural checks for PNG/JPEG/WebP/SVG/GLB/glTF/PDF/VTT/SRT), and collects declared outputs before workspace cleanup.
- Inspect and manage outputs/timelines via `source_artifacts_list`, `source_artifact_get`, `source_artifact_delete`, `source_timeline_get`, `source_timeline_update`, and `source_timeline_retime`.

## Artifact & Report Discipline

- Never store large binary recordings or generated outputs in canonical source; use project-scoped media inputs and collected artifacts.
- External artifacts submitted via `source_report_submit` remain `quarantined: true` (`UNTRUSTED_QUARANTINED`) and are never served as playable or trusted outputs.
