---
name: ux-usability-flow-architecture
description: Enforces task-first ERP/SaaS usability (5-second rule, zero-memorization auto-populated context, progressive disclosure, document lifecycle steppers, role-aware UI, and master-detail split workspaces) so apps are effortless to operate. Use when designing any dashboard, ERP, WMS, admin console, or transactional workflow.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Task-First UX & Usability Flow Architecture

Users think in **tasks and decisions**, never in database schemas or transaction codes. Grounded in Nielsen Norman Group (NN/G) usability heuristics, SAP Fiori task-based floorplans, and Dynamics 365 operational workspaces, every app must make the user's next action obvious within **5 seconds**.

## 1. Template-First + The 5-Second Rule
- **Template-First**: Start with Studio's built-in `dashboard-page` and `login-screen` (`ui_mutate_widget_tree(action: "insert_pattern")`) so collapsible sidebar, header, theme toggle, and user profile work out of the box, then customize `MainContent` for the domain.
- Every operational entry screen MUST answer *"What should I do first?"* above the fold.
- Include a visible **Action Queue / Next-Action Banner** summarizing pending work (e.g., *"1 Document Pending Your Approval"*) with a **1-click primary CTA** that takes the user straight to the task.
- Keep above-the-fold KPIs to **3–4 decision-driving metrics** (never clutter with passive vanity counts).

## 2. Zero-Memorization Rule (Auto-Populate Context)
- **NEVER force users to manually type SKU codes, document IDs, batch numbers, or read-only system quantities** that already exist in a list or table.
- Clicking a row/session in a Master-Detail workspace MUST automatically populate read-only context (`SKU`, `Product Name`, `Rack/Bin`, `Batch`, `System Qty`) via `ListGetField(...)` so the operator only inputs the **actual physical count** or decision.

## 3. Progressive Disclosure
- Show only the essential fields needed for 80–90% of cases upfront.
- Reveal secondary/conditional fields (such as **Variance Reason Code** or **Findings Notes**) only when relevant (e.g., `type: "if"` with `condition: "CountState.stokFisik <> CountState.stokSistem"`).
- Tuck advanced filters and audit history behind tabs or secondary panels rather than crowding the main canvas.

## 4. Document Lifecycle Stepper
- Every transactional or approval workflow (Opname, Purchase Order, Invoice, Leave Request) MUST display a clear **Lifecycle Stepper** (`1. Draft` → `2. Count / Execute` → `3. Review` → `4. Posted`) so operators always see the current stage and next owner.

## 5. Role-Aware UI (Prevent Errors, Don't Just Toast)
- Adapt visible primary actions and guidance to the active role (`Staff` vs `Supervisor`) using `type: "if"`:
  - Show **Supervisor** approval buttons (`Approve & Post`) only when `activeRole = "Supervisor"`.
  - Show **Staff** submission buttons (`Submit for Review`) + clear guidance when `activeRole <> "Supervisor"` instead of letting Staff click an unusable button that only fails with an error toast.

## 6. Master-Detail Split Workspace
- Keep the filterable list on the left and the contextual inspection/entry panel on the right so operators never lose their scroll position or filter state between items.
