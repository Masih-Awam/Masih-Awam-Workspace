import { create } from "zustand";
import * as api from "@/adapters/assistant-api";
import {
  continueMessage,
  focusOf,
  type AssistantMessage,
  type AssistantStatus,
  type ChatFocus,
  type Conversation,
  type Spec,
} from "@/domain/assistant";

interface AssistantState {
  status: AssistantStatus | null;
  conversations: Conversation[];
  activeId: string | null;
  /** What the current chat is about; null shows the start screen. */
  focus: ChatFocus | null;
  messages: AssistantMessage[];
  /** The reply being streamed, shown until it is saved. */
  draft: string | null;
  sending: boolean;
  error: string | null;
  /** A planner chat's spec so far; null for other chats and before the first reply. */
  spec: Spec | null;
  loadStatus: () => Promise<void>;
  loadConversations: () => Promise<void>;
  open: (conversation: Conversation) => Promise<void>;
  startNew: () => void;
  choose: (focus: ChatFocus) => void;
  send: (content: string) => Promise<void>;
  stop: () => void;
  remove: (id: string) => Promise<void>;
  /** Approves the spec's current phase and asks the planner for the next one. */
  approve: () => Promise<void>;
  disconnect: () => Promise<void>;
}

const message = (err: unknown) =>
  err instanceof Error && err.message ? err.message : "The assistant is not available right now.";

let controller: AbortController | null = null;

// Nothing is persisted in the browser: history lives at Masih Awam, tokens on the Workspace server.
export const useAssistantStore = create<AssistantState>()((set, get) => {
  /** A link Masih Awam no longer accepts sends the person back to "Connect". */
  const handle = (err: unknown) => {
    if (err instanceof api.AssistantError && err.code === "assistant_not_connected") {
      set((s) => ({ status: s.status ? { ...s.status, connected: false } : s.status, error: null }));
    } else {
      set({ error: message(err) });
    }
  };

  return {
    status: null,
    conversations: [],
    activeId: null,
    focus: null,
    messages: [],
    draft: null,
    sending: false,
    error: null,
    spec: null,

    loadStatus: async () => {
      try {
        set({ status: await api.fetchStatus() });
      } catch {
        set({ status: { configured: false, connected: false } });
      }
    },

    loadConversations: async () => {
      try {
        set({ conversations: await api.fetchConversations(), error: null });
      } catch (err) {
        handle(err);
      }
    },

    open: async (conversation) => {
      const id = conversation.id;
      get().stop();
      const focus = focusOf(conversation);
      set({ activeId: id, focus, messages: [], draft: null, error: null, spec: null });
      try {
        const [{ messages }, spec] = await Promise.all([
          api.fetchConversation(id),
          focus?.mode === "planner" ? api.fetchSpec(id) : Promise.resolve(null),
        ]);
        if (get().activeId === id) set({ messages, spec });
      } catch (err) {
        handle(err);
      }
    },

    startNew: () => {
      get().stop();
      set({ activeId: null, focus: null, messages: [], draft: null, error: null, spec: null });
    },

    choose: (focus) => set({ focus, activeId: null, messages: [], draft: null, error: null, spec: null }),

    send: async (content) => {
      const text = content.trim();
      if (!text || get().sending) return;
      controller = new AbortController();
      set({ sending: true, error: null, draft: "" });
      try {
        const { activeId, focus } = get();
        await api.sendMessage(
          {
            content: text,
            ...(activeId ? { conversation_id: activeId } : {}),
            ...(focus ? { mode: focus.mode, ...(focus.project ? { project_id: focus.project.id } : {}) } : {}),
          },
          (event) => {
            if (event.type === "start") {
              set((s) => ({
                activeId: event.conversation.id,
                messages: [...s.messages, event.message],
                conversations: [event.conversation, ...s.conversations.filter((c) => c.id !== event.conversation.id)],
              }));
            } else if (event.type === "delta") {
              set((s) => ({ draft: (s.draft ?? "") + event.text }));
            } else if (event.type === "done") {
              set((s) => ({
                messages: event.message ? [...s.messages, event.message] : s.messages,
                draft: null,
                ...(event.spec ? { spec: event.spec } : {}),
              }));
            } else {
              set({ error: event.detail });
            }
          },
          controller.signal,
        );
      } catch (err) {
        if (!(err instanceof DOMException && err.name === "AbortError")) handle(err);
      } finally {
        controller = null;
        const { draft, activeId, conversations } = get();
        set({ sending: false, draft: null });
        // A stopped or failed reply was kept as far as it got; show what was saved.
        const current = conversations.find((c) => c.id === activeId);
        if (draft && current) void get().open(current);
      }
    },

    stop: () => controller?.abort(),

    remove: async (id) => {
      try {
        await api.deleteConversation(id);
        set((s) => ({ conversations: s.conversations.filter((c) => c.id !== id) }));
        if (get().activeId === id) get().startNew();
      } catch (err) {
        handle(err);
      }
    },

    approve: async () => {
      const { activeId, sending } = get();
      if (!activeId || sending) return;
      try {
        const spec = await api.approveSpec(activeId);
        set({ spec, error: null });
        const next = continueMessage(spec.phase);
        if (next) await get().send(next);
      } catch (err) {
        handle(err);
      }
    },

    disconnect: async () => {
      try {
        await api.disconnect();
        get().startNew();
        set({ conversations: [], status: { configured: true, connected: false } });
      } catch (err) {
        handle(err);
      }
    },
  };
});
