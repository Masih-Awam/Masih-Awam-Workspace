# Projects & Workflow

## End-to-End Build Flow

```mermaid
flowchart LR
  P["1. Prompt / Spec"] --> UIUX["2. UI/UX Project (Pure HTML5)"]
  UIUX -- "User approves design" --> Split["3. Split into Domains"]
  Split --> DB["Database (Tables)"]
  Split --> BE["Backend (APIs & Logic)"]
  Split --> FE["Frontend (React + Vite)"]
  DB --> Pub["4. 1-Click Publish (Migrations + Codegen)"]
  BE --> Pub
  FE --> Pub
  Pub --> Run["5. Sandbox Runtime & Tests (:9000)"]
```

## UI/UX Live Preview & Navigation

```mermaid
sequenceDiagram
  participant P as Properties -> HTML Tab
  participant C as UiuxHtmlEditor (Canvas)
  participant S as /api/runtime/_preview-shell
  participant F as Inner srcdoc iframe
  P->>C: Edit raw HTML/CSS/JS
  C->>S: postMessage {type: "render", html}
  S->>F: frame.srcdoc = html
  Note over F: User clicks relative link (e.g. ../attendance/clock-in-out.html)
  F->>S: Intercept click, preventDefault()
  S->>C: postMessage {type: "preview-navigate", href}
  C->>C: Resolve href -> openElement(screenId)
```

- **Studio Canvas**: Full-width live preview (`Desktop` / `Tablet` / `Mobile` + `Full UI`), Toolbox auto-collapsed.
- **Properties → `HTML` Tab**: Direct raw HTML5/CSS/JS editor (custom fonts, `@keyframes`, inline `<script>`, external CDNs).
- **Published Output**: `screens/<folder>/<screen>.html` + `index.html` gallery + `manifest.json` + `server.mjs`.

## Capabilities by Project Kind

| Feature | UI/UX | Frontend | Backend | Full-stack | Database |
| --- | :---: | :---: | :---: | :---: | :---: |
| Screens & Folders | Yes | Yes | — | Yes | — |
| Raw HTML/CSS/JS Editor | Yes | — | — | — | — |
| Visual Widgets & Client Flows | — | Yes | — | Yes | — |
| Server Actions, Workflows & Timers | — | — | Yes | Yes | — |
| Exposed REST APIs & OpenAPI 3.1.0 | — | — | Yes | Yes | — |
| Entities & SQL Migrations | — | — | Yes | Yes | Yes |
| Sandbox Tests & Live Runtime | Preview | Vitest + Vite | Node + API | Both | Migrations |
