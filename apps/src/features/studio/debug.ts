import type { FlowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { runFlow } from "@/domain/run";
import { useStudioStore } from "@/store/studio-store";

let running: AbortController | null = null;

/**
 * Runs a flow and writes to the Debugger while it goes. Another run waits until the one before is over. A service is
 * run on its own, with the operation given, and nothing above it runs: only an action that calls it runs the service.
 */
export async function startRun(project: Project, action: FlowElement, operationId?: string): Promise<void> {
  if (running) return;
  const studio = useStudioStore.getState();
  studio.startDebug(action.name);
  running = new AbortController();
  try {
    await runFlow(project, action, { onLine: studio.pushDebugLine, signal: running.signal, operationId });
  } finally {
    running = null;
    useStudioStore.getState().finishDebug();
  }
}

export function stopRun(): void {
  running?.abort();
}
