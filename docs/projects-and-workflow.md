# Projects & Workflow

## End-to-End Build Flow

```mermaid
flowchart LR
  P["1. Prompt / Spec"] --> Split["2. Domain Projects"]
  Split --> DB["Database (Tables)"]
  Split --> BE["Backend (APIs & Logic)"]
  Split --> FE["Frontend / Full-stack (React + Vite)"]
  DB --> Pub["3. 1-Click Publish (Migrations + Codegen)"]
  BE --> Pub
  FE --> Pub
  Pub --> Run["4. Sandbox Runtime & Tests (:9000)"]
```

## Capabilities by Project Kind

| Feature | Frontend | Backend | Full-stack | Database |
| --- | :---: | :---: | :---: | :---: |
| Screens & Folders | Yes | — | Yes | — |
| Visual Widgets & Client Flows | Yes | — | Yes | — |
| Server Actions, Workflows & Timers | — | Yes | Yes | — |
| Exposed REST APIs & OpenAPI 3.1.0 | — | Yes | Yes | — |
| Entities & SQL Migrations | — | Yes | Yes | Yes |
| Sandbox Tests & Live Runtime | Vitest + Vite | Node + API | Both | Migrations |
