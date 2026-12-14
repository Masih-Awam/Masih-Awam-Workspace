import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";
import { installCandidateServerFake, type CandidateServerFake } from "../support/candidate-server-fake";
import { terminalAllowsApply } from "../../src/store/assistant-terminal";

type SendBody = { content?: string; action?: string; conversation_id?: string };
vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: vi.fn().mockResolvedValue({ ok: true, artifact: { ok: true, stack: "react", framework: "react", steps: [], files: [], hasZip: false, generatedAt: "2026-01-01T00:00:00Z" } }),
}));
const sendMessage = vi.fn<(body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<void>>();
const attach = vi.fn<(id: string, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<boolean>>();
vi.mock("@/adapters/assistant-api", () => ({
  AssistantError: class AssistantError extends Error {},
  sendMessage: (b: SendBody, onEvent: (e: AssistantEvent) => void, s: AbortSignal) => sendMessage(b, onEvent, s),
  approveSpec: () => Promise.resolve({}),
  fetchSpec: () => Promise.resolve({ phase: "requirements", requirements: "", design: "", tasks: "" }),
  listConversations: () => Promise.resolve([]),
  conversationMessages: () => Promise.resolve([]),
  fetchConversation: () => Promise.resolve({ messages: [], running: true }),
  attachConversationStream: (id: string, onEvent: (e: AssistantEvent) => void, s: AbortSignal) => attach(id, onEvent, s),
}));
const mem = new Map<string, string>();
const storage = { setItem: (k: string, v: string) => void mem.set(k, v), getItem: (k: string) => mem.get(k) ?? null, removeItem: (k: string) => void mem.delete(k) };
vi.stubGlobal("localStorage", storage);
vi.stubGlobal("sessionStorage", storage);

const { useAssistantStore } = await import("../../src/store/assistant-store");
const { useProjectsStore } = await import("../../src/store/projects-store");

const valid = {
  screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "H", props: { text: "Home" } }] }],
};
const validModel = {
  structures: [{ name: "Sku", fields: [{ name: "kode", type: "text" }] }],
  variables: [
    { name: "Skus", type: "list:Sku", value: [] },
    { name: "SkuDraft", type: "Sku", value: { kode: "K1" } },
  ],
  actions: [
    {
      name: "SaveSku",
      outputs: [{ name: "Result", type: "Sku" }],
      steps: [{ assign: [{ to: "Skus", value: "ListAppend(Skus, SkuDraft)" }, { to: "Result.kode", value: "\"K1\"" }] }],
    },
  ],
  screens: [{ name: "MasterDataScreen", route: "/master-data", widgets: [{ type: "text", name: "Heading", props: { text: "Master Data" } }] }],
  testSuites: [
    {
      name: "SaveSkuTest",
      layer: "logic",
      target: "SaveSku",
      cases: [
        {
          name: "sets Skus",
          assertions: [
            { kind: "succeeded", operator: "eq", expected: "true" },
            { kind: "outputField", target: "Result.kode", operator: "eq", expected: "K1" },
          ],
        },
      ],
    },
    {
      name: "MasterDataScreenTest",
      layer: "interface",
      target: "MasterDataScreen",
      cases: [{ name: "renders", steps: [{ action: "expectVisible", target: "Master Data" }], assertions: [{ kind: "succeeded", operator: "eq", expected: "true" }] }],
    },
  ],
};

const validContent = `<model>${JSON.stringify(validModel)}</model>`;
const invalidContent = `<model>${JSON.stringify({ variables: [], actions: [{ name: "SaveSku", steps: [{ assign: [{ to: "Skus", value: "[]" }] }] }], screens: [{ name: "MasterDataScreen", route: "/master-data", widgets: [] }] })}</model>`;
const content = `<model>${JSON.stringify(valid)}</model>`;
const saveProject = vi.fn().mockResolvedValue({ ok: true });

let ledger: CandidateServerFake;
beforeEach(() => {
  mem.clear();
  ledger = installCandidateServerFake();
  vi.clearAllMocks();
  saveProject.mockResolvedValue({ ok: true });
  useProjectsStore.setState({
    projects: [{ id: "p-t", name: "T", kind: "frontend", stackId: "react", updatedAt: "2026-12-09T00:00:00Z", elements: [], folders: [] } as never],
    saveProject,
  });
  useAssistantStore.setState({ activeId: "11111111-1111-4111-8111-111111111111", mode: "chat", project: { id: "p-t", name: "T", kind: "frontend" }, messages: [], sending: false, approvalStatus: "idle", spec: null, error: null });
});

describe("terminal outcome gate", () => {
  it("allows apply only for a successful, failure-free terminal outcome", () => {
    for (const outcome of ["completed", "verified_complete", "generated_unapplied", "applied_unverified", "incomplete_resumable"]) expect(terminalAllowsApply({ outcome })).toBe(true);
    for (const outcome of ["blocked", "failed", "canceled", "mystery", undefined]) expect(terminalAllowsApply({ outcome })).toBe(false);
    expect(terminalAllowsApply({ outcome: "completed", failure: { code: "x" } as never })).toBe(false);
  });

  it("does not mutate the project when a blocked terminal event carries an earlier valid model block", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({
        type: "done",
        outcome: "blocked",
        failure: { origin: "nexus", stage: "preflight_validation", code: "preflight_validation_failed", message: "Kpis is not declared", diagnostics: [], retryable: false } as never,
        message: { id: "m-blocked", role: "assistant", content },
      });
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(saveProject).not.toHaveBeenCalled();
    expect(useAssistantStore.getState().error).toContain("Kpis is not declared");
  });

  it("does not apply a canceled or outcome-less terminal event either", async () => {
    for (const outcome of ["canceled", undefined]) {
      sendMessage.mockImplementationOnce((_b, onEvent) => {
        onEvent({ type: "done", ...(outcome ? { outcome } : {}), message: { id: `m-${String(outcome)}`, role: "assistant", content } });
        return Promise.resolve();
      });
      await useAssistantStore.getState().send("Build");
    }
    expect(saveProject).not.toHaveBeenCalled();
  });

  it("applies a successful terminal event exactly once", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({ type: "done", outcome: "generated_unapplied", message: { id: "m-ok", role: "assistant", content } });
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(saveProject).toHaveBeenCalledTimes(1);
  });

  it("a reattached stream follows the same gate and surfaces the typed failure", async () => {
    attach.mockImplementationOnce((_id, onEvent) => {
      onEvent({
        type: "done",
        outcome: "failed",
        failure: { origin: "provider", stage: "provider_invocation", code: "provider_failed", message: "upstream broke", diagnostics: [], retryable: false } as never,
        message: { id: "m-re", role: "assistant", content },
      });
      return Promise.resolve(true);
    });
    await useAssistantStore.getState().open({ id: "11111111-1111-4111-8111-111111111111", title: "T", running: true });
    expect(attach).toHaveBeenCalledTimes(1);
    expect(saveProject).not.toHaveBeenCalled();
    expect(useAssistantStore.getState().error).toContain("upstream broke");
  });

  const evidence = (completedRoutes: string[] = ["/master-data"]) => ({
    authorized: true as const,
    completedRouteIds: ["r1"],
    completedRoutes,
    nextRoutes: ["r2"],
    checkpoint: { planId: "plan-1", completedRouteIds: ["r1"], revision: null },
  });
  const group = (id: string, continuation: ReturnType<typeof evidence> | undefined, body = validContent) => ({
    type: "done" as const,
    outcome: "incomplete_resumable",
    ...(continuation ? { continuation } : {}),
    message: { id, role: "assistant" as const, content: body },
  });
  const finalDone = (onEvent: (e: AssistantEvent) => void) => onEvent({ type: "done", outcome: "completed", message: { id: "g2", role: "assistant", content: "Done." } });

  it("authorizes the next group only from continuation evidence whose group was saved, and presents its checkpoint", async () => {
    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent(group("g1", evidence()));
        return Promise.resolve();
      })
      .mockImplementationOnce((_b, onEvent) => {
        finalDone(onEvent);
        return Promise.resolve();
      });
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0]).toMatchObject({ action: "approve_handoff", continuation_checkpoint: { plan_id: "plan-1", completed_route_ids: ["r1"] } });
  });

  it("never continues from a bare incomplete_resumable outcome without evidence", async () => {
    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent(group("g1", undefined));
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(1);
  });

  it("never continues when the acknowledged group is not what was saved", async () => {
    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent(group("g1", evidence(["/master-data", "/never-saved"])));
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(1);
  });

  it("never continues after a group whose gate failed, even with evidence", async () => {
    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent(group("g1", evidence(), invalidContent));
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(1);
    expect(useAssistantStore.getState().error).toBeTruthy();
  });

  it("does not continue the same group twice (reload or another tab already claimed it)", async () => {
    const answer = () =>
      sendMessage
        .mockImplementationOnce((_b, onEvent) => {
          onEvent(group("g1", evidence()));
          return Promise.resolve();
        })
        .mockImplementationOnce((_b, onEvent) => {
          finalDone(onEvent);
          return Promise.resolve();
        });
    answer();
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(2);
    sendMessage.mockClear();
    useProjectsStore.setState({ projects: [{ id: "p-t", name: "T", kind: "frontend", stackId: "react", updatedAt: "2026-12-09T00:00:00Z", elements: [], folders: [] } as never] });
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent(group("g1-again", evidence()));
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build");
    expect(sendMessage).toHaveBeenCalledTimes(1);
  });

  it("revalidates a retained candidate deterministically: no model call, refreshed diagnostics when it still fails", async () => {
    const { retainRejectedCandidate } = await import("../../src/store/assistant-candidate");
    await retainRejectedCandidate("p-t", JSON.parse(invalidContent.slice(7, -8)), ["old diagnostic"], undefined, undefined, "rev-1");
    await useAssistantStore.getState().revalidateRetained();
    expect(sendMessage).not.toHaveBeenCalled();
    expect(saveProject).not.toHaveBeenCalled();
    expect(useAssistantStore.getState().error).toContain("Revalidation blocked");
    expect(useAssistantStore.getState().blockedIssues.join(" ")).toContain('assign target "Skus"');
    expect(ledger.candidate()?.status).toBe("rejected");
  });

  it("commits and resolves a retained candidate that now passes every gate, still with no model call", async () => {
    const { retainRejectedCandidate } = await import("../../src/store/assistant-candidate");
    await retainRejectedCandidate("p-t", validModel as never, ["old diagnostic"], undefined, undefined, "rev-1");
    await useAssistantStore.getState().revalidateRetained();
    expect(sendMessage).not.toHaveBeenCalled();
    expect(saveProject).toHaveBeenCalledTimes(1);
    expect(ledger.candidate()).toBeNull();
    expect(useAssistantStore.getState().error).toBeNull();
  });

  it("refuses when nothing is retained", async () => {
    await useAssistantStore.getState().revalidateRetained();
    expect(useAssistantStore.getState().error).toBe("No candidate is retained for this project.");
    expect(saveProject).not.toHaveBeenCalled();
  });
});
