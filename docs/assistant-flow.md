# Workspace Assistant Flow

## Overview

Workspace handles the assistant across two local layers and treats Nexus as an upstream OIDC/SSE orchestration service:
1. **Go Fiber Proxy & Redaction Layer (`backend/internal/http/ai_*.go`)**: Manages OIDC tokens, builds redacted project snapshots (`ai_context.go`, `ai_context_redact.go`), relays SSE streams (`relaySSE`), records local trace stages (`/api/v1/ai/trace-events`), and forwards verification receipts.
2. **React/Zustand Client Driver (`apps/src/store/assistant-*.ts`)**: Applies generated models/screens, enforces 3 sequential verification gates (with `sandboxd` for codegen/build), sends `VerificationReceipt`s, drives multi-group continuation (`authorizeNextGroup`), and runs user-authorized fix loops (`runFixLoop`).

---

## 1. Proxy, Context Redaction & OIDC Relay

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant UI as Workspace SPA (assistant-store.ts)
    participant Go as Go Fiber (:8787 ai_handlers.go)
    participant Redact as Snapshot & Redactor (ai_context*.go)
    participant NX as Upstream Nexus (/api/v1/chat/*)

    User->>UI: Send prompt / Approve / Fix
    UI->>Go: POST /api/v1/ai/messages (cookie + sameOrigin)
    Go->>Redact: snapshotFor() + sanitizedProjectSummary()
    Redact-->>Go: Compact snapshot (secrets/tokens redacted)
    Go->>NX: POST /api/v1/chat/messages (Bearer OIDC + traceparent)

    loop SSE Relay (relaySSE)
        NX-->>Go: start / status / thinking / delta / done / error
        Go-->>UI: Forward SSE (inject interruptedEvent if stream drops)
    end

    UI->>Go: POST /api/v1/ai/trace-events (stage timings & UI outcomes)
    UI->>Go: POST /api/v1/ai/conversations/:id/verification (VerificationReceipt)
    Go->>NX: Forward receipt (Bearer OIDC)
```

---

## 2. Post-Stream Apply, 3 Verification Gates, Continuation & Fix Loop

```mermaid
flowchart TD
    A["SSE done received (assistant-store.ts)"] --> B{"outcome == diagnostics_needed?"}
    B -->|"Yes"| B1["diagnosticsFollowUp() -> resend -> fixAllDiagnostics()"]
    B -->|"No"| C{"terminalAllowsApply(done)? (assistant-terminal.ts)"}

    C -->|"No (failure != null or invalid outcome)"| C1["Do NOT apply; surface causal error + traceId"]
    C -->|"Yes"| D["applyGeneratedScreens() (extract base64 assets, stage candidate)"]

    D --> D1{"Requires approval or stale candidate?"}
    D1 -->|"Yes"| D2["Show PendingApproval or Stale Candidate banner"]
    D1 -->|"No"| G1["Gate 1: collectProjectIssues (TrueChange / Schema / Ref)"]

    G1 --> G2["Gate 2: collectTestStructureIssues (Unit tests & 100% coverage scope)"]
    G2 --> G3["Gate 3: collectCodegenIssues (Linter, Build & Browser check via sandboxd)"]

    G3 --> R{"Total issues == 0?"}
    R -->|"Yes"| OK1["Send VerificationReceipt to /api/v1/ai/conversations/:id/verification"]
    OK1 --> OK2{"authorizeNextGroup(): checkpoint match & steps < 40?"}
    OK2 -->|"Yes"| NEXT["Auto-send approve_handoff for next dependency group"]
    OK2 -->|"No"| DONE["Completed (green)"]

    R -->|"No (Fail-Closed)"| BLK["Hold in blockedIssues + traceId (NO auto-loop)"]
    BLK --> U1["User clicks Fix 1x -> fixBlockedIssues()"]
    BLK --> U2["User clicks Revalidate -> revalidateRetained() (0 LLM calls)"]
    BLK --> U3["User clicks Fix All -> runFixLoop() (assistant-fix-loop.ts)"]

    U3 --> FL["Fix Loop (max 100 rounds): >=2x stubborn -> isolate 1-by-1; >=4x -> park; issues increased -> undoRound; 3 idle rounds -> STOP"]
```

---

## 3. Key Source Files & Audit Focus

- **Go Proxy & OIDC Relay**: `backend/internal/http/ai_handlers.go`, `backend/internal/http/ai_verification.go`
- **Snapshot & Secret Redaction**: `backend/internal/http/ai_context.go`, `backend/internal/http/ai_context_redact.go`
- **Client Store & Stream Resume**: `apps/src/store/assistant-store.ts`, `apps/src/store/assistant-store-helpers.ts`
- **Terminal Gate & Group Driver**: `apps/src/store/assistant-terminal.ts` (`terminalAllowsApply`, `authorizeNextGroup`)
- **Ledger & Revalidation**: `apps/src/store/assistant-ledger-actions.ts` (`fixBlockedIssues`, `revalidateRetained`, `resumeBuild`)
- **Fix Loop**: `apps/src/store/assistant-fix-loop.ts` (`runFixLoop`, `undoRound`)

### Audit Scope
1. Snapshot construction & secret redaction fidelity (`ai_context*.go`).
2. SSE relay & stream-resume resilience on disconnect/reload.
3. Candidate ledger, stale-state handling, and 3-gate verification bottlenecks.
4. `authorizeNextGroup` & `runFixLoop` UX plus `/api/v1/ai/trace-events` observability.
