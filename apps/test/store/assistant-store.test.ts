import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";
import { installCandidateServerFake } from "../support/candidate-server-fake";

type SendBody = { content?: string; action?: string; conversation_id?: string; validation_issues?: string[] };
// Deterministic verifier: build verification is a mandatory gate, so it is mocked as an explicit passing result
// (never left to fail open on a missing network).
vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: vi.fn().mockResolvedValue({
    ok: true,
    artifact: {
      ok: true,
      stack: "react",
      framework: "react",
      steps: [{ name: "Lint", ok: true, durationMs: 1 }],
      files: [],
      hasZip: false,
      generatedAt: "2026-01-01T00:00:00Z",
    },
  }),
}));
const sendMessage = vi.fn<(body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<void>>();
const approveSpec = vi.fn<(id: string) => Promise<Record<string, unknown>>>();
const fetchSpec = vi.fn<(id: string) => Promise<Record<string, unknown>>>();
vi.mock("@/adapters/assistant-api", () => ({
  AssistantError: class AssistantError extends Error {
    code?: string;
    status?: number;
  },
  sendMessage: (body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => sendMessage(body, onEvent, signal),
  approveSpec: (id: string) => approveSpec(id),
  fetchSpec: (id: string) => fetchSpec(id),
  listConversations: () => Promise.resolve([]),
  conversationMessages: () => Promise.resolve([]),
  attachConversationStream: () => Promise.resolve(false),
}));

const storage = { setItem: vi.fn(), getItem: () => null, removeItem: vi.fn() };
vi.stubGlobal("localStorage", storage);
vi.stubGlobal("sessionStorage", storage);

const { useAssistantStore } = await import("../../src/store/assistant-store");
const { collectProjectIssues } = await import("../../src/store/assistant-store-helpers");
const { useProjectsStore } = await import("../../src/store/projects-store");
const { canApprove, specApprovalBlocker } = await import("../../src/domain/assistant");

const stopped: AssistantEvent = {
  type: "error",
  code: "molab_unavailable",
  detail: "Molab image generator is unavailable: Molab notebook is not reachable.",
};

beforeEach(() => {
  installCandidateServerFake();
  vi.clearAllMocks();
  fetchSpec.mockResolvedValue({ phase: "requirements", requirements: "", design: "", tasks: "" });
  useAssistantStore.setState({
    activeId: "11111111-1111-4111-8111-111111111111",
    mode: "chat",
    project: { id: "p1", name: "Cafe", kind: "uiux" },
    messages: [],
    sending: false,
    approvalStatus: "idle",
    spec: null,
    error: null,
    imageIssue: null,
  });
});

describe("assistant store when the image generator is down", () => {
  it("keeps the reason apart from ordinary errors, so the person can choose", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent(stopped);
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build the home screen");
    expect(useAssistantStore.getState()).toMatchObject({ imageIssue: stopped.type === "error" ? stopped.detail : "", error: null });
  });

  it("still shows other errors as errors", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({ type: "error", code: "model_failed", detail: "The model answered HTTP 500." });
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build the home screen");
    const state = useAssistantStore.getState();
    // The original causal error is preserved verbatim and correlated with the operation trace ID.
    expect(state.error).toMatch(/^The model answered HTTP 500\. \[Trace: [0-9a-f]{32}\]$/);
    expect(state.imageIssue).toBeNull();
  });

  it("continues the same conversation with an opaque action and no text, then clears the notice", async () => {
    useAssistantStore.setState({ imageIssue: "Molab image generator is unavailable: down." });
    sendMessage.mockResolvedValueOnce(undefined);
    await useAssistantStore.getState().continueWithoutImages();
    expect(sendMessage).toHaveBeenCalledTimes(1);
    const body = sendMessage.mock.calls[0]![0];
    expect(body).toMatchObject({ action: "continue_without_molab", conversation_id: "11111111-1111-4111-8111-111111111111" });
    expect(body.content).toBeUndefined();
    expect(useAssistantStore.getState().imageIssue).toBeNull();
  });

  it("lets the person cancel", () => {
    useAssistantStore.setState({ imageIssue: "down" });
    useAssistantStore.getState().dismissImageIssue();
    expect(useAssistantStore.getState().imageIssue).toBeNull();
    expect(sendMessage).not.toHaveBeenCalled();
  });

  it("collects deduplicated errors first then warnings for zero-warning verification", () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [
            {
              id: "s1",
              name: "Home",
              kind: "screen",
              route: "/",
              inputs: [],
              locals: [],
              handlers: {},
              widgets: [],
              actions: [],
              html: "<html><body><a href='/missing'>Go</a><p>⏳ Pending</p></body></html>",
            },
          ],
        } as never,
      ],
    });
    const issues = collectProjectIssues("p1", [
      "[warning] Duplicate warning",
      "[warning] Duplicate warning",
      "[error] Critical broken tag",
    ]);
    expect(issues[0]).toBe("[error] Critical broken tag");
    expect(issues.filter((i) => i === "[warning] Duplicate warning")).toHaveLength(1);
    expect(issues.some((i) => i.includes("raw Unicode emoji"))).toBe(true);
  });

  it("holds unverified completion replies, stops at the first failed gate, and fixes only on explicit user action", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [],
        } as never,
      ],
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    });

    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          outcome: "generated_unapplied",
          message: {
            id: "m1",
            role: "assistant",
            content: '<screen name="Home" route="/"><html><body><a href="/missing">Go</a><p>⏳ Pending</p></body></html></screen>\n\nBuilt Home.',
          },
        });
        return Promise.resolve();
      })
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          outcome: "generated_unapplied",
          message: {
            id: "m2",
            role: "assistant",
            content: '<screen name="Home" route="/"><html><body><main><h1>Home</h1></main></body></html></screen>\n\nVerified clean.',
          },
        });
        return Promise.resolve();
      });

    await useAssistantStore.getState().send("Build Home");
    // Zero automatic model retries: the first failed gate is terminal until the user authorizes a fix.
    expect(sendMessage).toHaveBeenCalledTimes(1);
    expect(useAssistantStore.getState().error).toContain("Verification blocked:");
    expect(useAssistantStore.getState().blockedIssues.length).toBeGreaterThanOrEqual(2);

    await useAssistantStore.getState().fixBlockedIssues();
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0].action).toBe("fix_validation");
    expect(sendMessage.mock.calls[1]![0].validation_issues?.length).toBeGreaterThanOrEqual(2);
    expect(useAssistantStore.getState().error).toBeNull();
    expect(useAssistantStore.getState().blockedIssues).toEqual([]);
    expect(useAssistantStore.getState().messages.map((m) => m.id)).toEqual(["m1", "m2"]);
  });

  it("never loops: a failing build and a failing explicit fix each stop after exactly one model call", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [],
        } as never,
      ],
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    });

    const brokenReply = '<screen name="Home" route="/"><html><body><p>⏳ Still broken</p></body></html></screen>';
    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent({
        type: "done",
        outcome: "generated_unapplied",
        message: { id: `m-${sendMessage.mock.calls.length}`, role: "assistant", content: brokenReply },
      });
      return Promise.resolve();
    });

    await useAssistantStore.getState().send("Build Home");
    expect(sendMessage).toHaveBeenCalledTimes(1);
    expect(useAssistantStore.getState().error).toContain("Verification blocked:");

    await useAssistantStore.getState().fixBlockedIssues();
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(useAssistantStore.getState().error).toContain("Verification blocked:");
  });
});

describe("assistant spec approval and build handoff", () => {
  it("uses authoritative approvability and surfaces blockers for invalid contracts", () => {
    const blockedSpec = {
      phase: "requirements" as const,
      requirements: "# Plan",
      design: "",
      tasks: "",
      approvable: false,
      approval_blocker: "routes.0.layoutFamily: Invalid option",
    };
    expect(canApprove(blockedSpec)).toBe(false);
    expect(specApprovalBlocker(blockedSpec)).toBe("routes.0.layoutFamily: Invalid option");
    expect(
      canApprove({
        ...blockedSpec,
        approvable: true,
        approval_blocker: null,
      }),
    ).toBe(true);
  });

  it("prevents duplicate approve calls and recovers via resumeBuild on handoff failure", async () => {
    let resolveApprove!: (value: Record<string, unknown>) => void;
    approveSpec.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveApprove = resolve;
        }),
    );
    sendMessage.mockRejectedValueOnce(new Error("Build handoff network failure"));

    useAssistantStore.setState({
      spec: {
        phase: "requirements",
        requirements: "# Valid Plan",
        design: "",
        tasks: "",
        approvable: true,
        approval_blocker: null,
      },
    });

    const first = useAssistantStore.getState().approve();
    expect(useAssistantStore.getState().approvalStatus).toBe("approving");

    // Duplicate click while approving must be ignored.
    await useAssistantStore.getState().approve();
    expect(approveSpec).toHaveBeenCalledTimes(1);

    resolveApprove({ phase: "done", requirements: "# Valid Plan", design: "", tasks: "", approvable: false });
    await first;

    expect(useAssistantStore.getState().spec?.phase).toBe("done");
    expect(useAssistantStore.getState().approvalStatus).toBe("handoff_failed");
    expect(useAssistantStore.getState().error).toContain("Build handoff network failure");

    // Resume Build must call approve_handoff without re-calling approveSpec.
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({ type: "done", message: { id: "m-build", role: "assistant", content: "Built." } });
      return Promise.resolve();
    });
    await useAssistantStore.getState().resumeBuild();
    expect(approveSpec).toHaveBeenCalledTimes(1);
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0]).toMatchObject({ action: "approve_handoff" });
    expect(useAssistantStore.getState().approvalStatus).toBe("idle");
  });

  it("refreshes spec and resets approvalStatus when approveSpec fails", async () => {
    approveSpec.mockRejectedValueOnce(new Error("409 invalid_phase"));
    fetchSpec.mockResolvedValueOnce({
      phase: "requirements",
      requirements: "# Blocked Plan",
      design: "",
      tasks: "",
      approvable: false,
      approval_blocker: "Missing contract",
    });

    await useAssistantStore.getState().approve();
    expect(fetchSpec).toHaveBeenCalledWith("11111111-1111-4111-8111-111111111111");
    expect(useAssistantStore.getState().approvalStatus).toBe("idle");
    expect(useAssistantStore.getState().spec?.approvable).toBe(false);
    expect(useAssistantStore.getState().error).toContain("409 invalid_phase");
  });

  it("stops on repairable staged compiler diagnostics with the original cause, and applies the explicit fix once", async () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({
      projects: [
        {
          id: "p-fe",
          name: "Stock Opname",
          kind: "frontend",
          stackId: "react",
          updatedAt: "2026-12-09T00:00:00Z",
          elements: [],
          folders: [],
        } as never,
      ],
      saveProject,
    });
    useAssistantStore.setState({ project: { id: "p-fe", name: "Stock Opname", kind: "frontend" } });

    const invalidModel = {
      variables: [],
      actions: [{ name: "SaveSku", steps: [{ assign: [{ to: "Skus", value: "[]" }] }] }],
      screens: [{ name: "MasterDataScreen", route: "/master-data", widgets: [] }],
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

    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          outcome: "generated_unapplied",
          message: { id: "m-bad", role: "assistant", content: `<model>${JSON.stringify(invalidModel)}</model>` },
        });
        return Promise.resolve();
      })
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          outcome: "generated_unapplied",
          message: { id: "m-good", role: "assistant", content: `<model>${JSON.stringify(validModel)}</model>` },
        });
        return Promise.resolve();
      });

    await useAssistantStore.getState().send("", "approve_handoff");
    expect(sendMessage).toHaveBeenCalledTimes(1);
    expect(useAssistantStore.getState().error).toContain('assign target "Skus"');
    expect(useAssistantStore.getState().blockedIssues[0]).toContain('assign target "Skus"');

    await useAssistantStore.getState().fixBlockedIssues();
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0]).toMatchObject({ action: "fix_validation" });
    expect(sendMessage.mock.calls[1]![0].validation_issues?.[0]).toContain('assign target "Skus"');
    expect(useAssistantStore.getState().error).toBeNull();
    expect(useAssistantStore.getState().messages.map((m) => m.id).at(-1)).toBe("m-good");
  });

  it("stops staged compiler failures after one call each, never looping, and keeps the original diagnostic", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p-fe-2",
          name: "Stock Opname",
          kind: "frontend",
          stackId: "react",
          updatedAt: "2026-12-09T00:00:00Z",
          elements: [],
          folders: [],
        } as never,
      ],
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    });
    useAssistantStore.setState({ project: { id: "p-fe-2", name: "Stock Opname", kind: "frontend" } });

    const brokenReply = `<model>${JSON.stringify({
      variables: [],
      actions: [{ name: "SaveSku", steps: [{ assign: [{ to: "Skus", value: "[]" }] }] }],
      screens: [{ name: "MasterDataScreen", route: "/master-data", widgets: [] }],
    })}</model>`;

    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent({
        type: "done",
        outcome: "generated_unapplied",
        message: { id: `m-${sendMessage.mock.calls.length}`, role: "assistant", content: brokenReply },
      });
      return Promise.resolve();
    });

    await useAssistantStore.getState().send("", "approve_handoff");
    expect(sendMessage).toHaveBeenCalledTimes(1);
    expect(useAssistantStore.getState().error).toContain('assign target "Skus"');

    await useAssistantStore.getState().fixBlockedIssues();
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(useAssistantStore.getState().error).toContain('assign target "Skus"');
  });
});
