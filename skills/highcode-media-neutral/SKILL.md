---
name: highcode-media-neutral
description: Engine-neutral media, audio, manual subtitle timeline, 3D, image, and document authoring guidance for High-Code projects using declared Makefile targets without forcing Remotion or a web server.
---

# Engine-Neutral Media & Artifact Guidance

Do **not** assume or force Remotion or a web server for generic High-Code media, motion graphics, audio, 3D, or document tasks.

## Supported Approaches

- **Frame sequences / FFmpeg CLI**: Procedural frame generation (Python, Node, Go, Rust) + deterministic FFmpeg encoding (`fps`, dimensions, codec, `+faststart`, `libmp3lame`).
- **Manual Subtitle Timeline (`media.timeline.json`)**: Store editable subtitle cues (`id`, `startSec`, `endSec`, `text`), language, and optional video metadata in `media.timeline.json` (or `timelinePath` declared in `mawam.workspace.json`). The Studio manual subtitle editor previews cues directly on rendered videos without rerendering, while visual/animation/narration source changes remain coding-agent tasks via `source_apply_changeset` + `make:<target>`.
- **Native C/C++ / Rust**: Offscreen procedural rendering when the target toolchain is admitted in the sandbox.
- **Remotion**: Use only when the user or project explicitly requests Remotion.

## Declared Makefile Artifact Contract (`mawam.workspace.json`)

Declare bounded artifact targets in `mawam.workspace.json` under `artifacts.targets` and run them via `source_job_start` (`taskId: "make:<target>"`, `executionMode: "workspace_sandbox"`):

- Each target maps to a real `Makefile` target and lists bounded relative `outputs` (`path`, optional `label`, optional `optional: true`).
- The broker validates, hashes, inspects (`ffprobe`/`ffmpeg` decode for media, structural checks for PNG/JPEG/WebP/SVG/GLB/glTF/PDF/VTT/SRT), and collects declared outputs before workspace cleanup.
- Inspect and manage outputs/timelines via `source_artifacts_list`, `source_artifact_get`, `source_artifact_delete`, `source_timeline_get`, and `source_timeline_update`.

## Artifact & Report Discipline

- Never store large binary outputs in canonical source; use collected artifacts (`ArtifactRegistry`).
- External artifacts submitted via `source_report_submit` remain `quarantined: true` (`UNTRUSTED_QUARANTINED`) and are never served as playable or trusted outputs.
