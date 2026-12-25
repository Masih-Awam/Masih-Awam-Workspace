---
name: highcode-media-neutral
description: Engine-neutral media and video authoring guidance for High-Code projects (FFmpeg, frame sequences, browser, or native C/C++/Rust) without forcing Remotion.
---

# Engine-Neutral Media & Video Guidance

Do **not** assume or force Remotion for generic High-Code media or video tasks.

## Supported Approaches

- **Frame sequences / FFmpeg CLI**: Procedural frame generation + deterministic encoding (`fps`, dimensions, codec).
- **Browser / Canvas / WebGL**: Only when the project explicitly targets a browser runtime.
- **Native C/C++ / Rust**: Offscreen procedural rendering when the target toolchain is available in the agent environment.
- **Remotion**: Use only when the user or project explicitly requests Remotion.

## Artifact & Report Discipline

- Never store large generated binary outputs or temporary frames in canonical source when they belong in disposable caches.
- Attach bounded artifact metadata (`path`, `mediaType`, `sizeBytes`, `sha256`) to `source_report_submit`; all external artifacts are marked `quarantined: true` and `AGENT_REPORTED`.
