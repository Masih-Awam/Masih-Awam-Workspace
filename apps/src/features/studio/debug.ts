import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import type { FlowTelemetry } from "@/domain/flow-telemetry";
import { isUiElement, type FlowElement, type UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { runFlow, runLifecycle } from "@/domain/run";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";

let running: AbortController | null = null;
let telemetry: Promise<FlowTelemetry> | undefined;
const endpoint: string | undefined = import.meta.env.VITE_OTEL_EXPORTER_OTLP_ENDPOINT?.trim();

function loadTelemetry(): Promise<FlowTelemetry> | undefined {
  if (!endpoint) return;
  telemetry ??= import("./telemetry").then(({ createOtlpTelemetry }) => createOtlpTelemetry(endpoint).telemetry);
  return telemetry;
}

/**
 * Runs a flow and writes to the Debugger while it goes. Another run waits until the one before is over. A service is
 * run on its own, with the operation given, and nothing above it runs: only an action that calls it runs the service.
 */
export async function startRun(project: Project, action: FlowElement | UiElement, operationId?: string): Promise<void> {
  if (running) return;
  const studio = useStudioStore.getState();
  const role = studio.projectId === project.id && project.elements.find(
    (element) => element.kind === "role" && element.id === studio.debugRoleId,
  );
  studio.startDebug(action.name);
  if (role) studio.pushDebugLine({ level: "info", text: `Simulated role: ${role.name}`, depth: 0 });
  running = new AbortController();
  try {
    const exporter = await loadTelemetry()?.catch(() => {
      telemetry = undefined;
      studio.pushDebugLine({ level: "info", text: "OpenTelemetry could not start. Check the OTLP endpoint configuration.", depth: 0 });
      return undefined;
    });
    const options = { onLine: studio.pushDebugLine, signal: running.signal, operationId, telemetry: exporter, roleIds: role ? [role.id] : [], projects: useProjectsStore.getState().projects, runEntityAction: executeEntityAction, runCrypto: executeCrypto };
    // A screen or block runs what its lifecycle events run, in order; anything else is a flow.
    if (isUiElement(action)) await runLifecycle(project, action, options);
    else await runFlow(project, action, options);
  } finally {
    running = null;
    useStudioStore.getState().finishDebug();
  }
}

export function stopRun(): void {
  running?.abort();
}
