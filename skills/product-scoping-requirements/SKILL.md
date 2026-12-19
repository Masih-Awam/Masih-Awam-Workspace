---
name: product-scoping-requirements
description: Translates vague user ideas into structured MVP scopes, feature-to-screen maps, data/action requirements, and clear acceptance criteria. Use when starting a new app, clarifying ambiguous requirements, or planning multi-screen features.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Product Scoping & Requirements Engineering

Never jump straight into building screens from a vague one-liner. Turn ambiguity into a crisp, buildable scope first.

## 1. Deconstruct the Request

Identify these 5 essentials before designing Data or UI:
1. **Target Users & Roles**: Who uses the app (e.g., Admin, Staff, Public Visitor) and what permissions differ?
2. **Core Job-to-be-Done**: The single primary outcome the user needs on day one.
3. **MVP vs. Nice-to-Have**: Separate must-have workflows from phase-2 bells and whistles so the first release stays focused and reliable.
4. **Domain Vocabulary**: Use the user's real business terms (e.g., *Stock Opname*, *Warehouse*, *Batch*, *Discrepancy*) instead of generic `"Item"` / `"Record"`.
5. **Key Constraints**: Auth requirements (`anyone` vs `signedIn`), audit trails, approval gates, or external integrations.

## 2. Feature-to-Layer Mapping

Map every agreed feature across all 4 Workspace layers before calling mutation tools:

| Feature | Data (`entity` / `structure`) | Logic (`repositoryAction` / `exposedService` / `clientAction`) | Interface (`screen` / `block`) |
| --- | --- | --- | --- |
| e.g., Submit Opname | `OpnameSession`, `OpnameLine` | `SaveOpnameSession`, `POST /opname-sessions` | `OpnameForm` screen + `SessionTable` |

## 3. Edge Cases & States to Specify Upfront

For every screen and workflow, define:
- **Empty State**: What appears when zero records exist + primary CTA to create the first one.
- **Validation Rules**: Required fields, numeric bounds (e.g., `qty >= 0`), unique constraints.
- **Error Recovery**: Clear user feedback (`feedbackMessage` error) without losing form input.
- **Destructive Actions**: Confirmation dialog or explicit gate before delete/reset.

## 4. When to Ask Clarifying Questions

If a requirement has multiple valid business interpretations (e.g., approval workflow, multi-tenant vs single-org, auth vs public):
- Ask **2–4 concise, high-impact questions** with recommended defaults so the user can confirm in one reply.
- Once confirmed, lock the scope and execute cleanly in `Design Tokens -> Data -> Logic -> Interface` order.
