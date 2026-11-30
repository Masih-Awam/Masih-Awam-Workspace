import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import type { FlowTelemetry } from "@/domain/flow-telemetry";
import { isUiElement, type ExposedServiceElement, type FlowElement, type ServerActionElement, type ServiceOperation, type UiElement, type VariableElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { runFlow, runLifecycle } from "@/domain/run";
import { authLabel, protocolOf } from "@/domain/services";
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
export async function startRun(
  project: Project,
  action: FlowElement | UiElement,
  operationId?: string,
  handlerContext?: { service: ExposedServiceElement; operation: ServiceOperation },
): Promise<void> {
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
    const options = { onLine: studio.pushDebugLine, signal: running.signal, operationId, telemetry: exporter, roleIds: role ? [role.id] : [], projects: useProjectsStore.getState().projects, runEntityAction: executeEntityAction, runQuery: executeQuery, runCrypto: executeCrypto };
    if (handlerContext) {
      const { service, operation } = handlerContext;
      const def = protocolOf(service.protocol);
      const routeLabel = def.usesHttpMethod ? `${operation.httpMethod} ${service.address}${operation.route}` : `${service.address}${operation.route}`;
      studio.pushDebugLine({ level: "info", text: `Handler: ${routeLabel}`, depth: 0 });
      if (service.auth.type === "none") {
        studio.pushDebugLine({ level: "info", text: "Auth: None (public service)", depth: 0 });
      } else if (operation.allowAnonymous) {
        studio.pushDebugLine({ level: "info", text: `Auth: Public (skips ${authLabel(service.auth.type, service.protocol)})`, depth: 0 });
      } else if (service.auth.type === "action") {
        const authAction = project.elements.find((el): el is ServerActionElement => el.kind === "serverAction" && el.id === service.auth.authActionId);
        if (!authAction) {
          studio.pushDebugLine({ level: "error", text: "Auth middleware Server Action is missing.", depth: 0 });
          return;
        }
        studio.pushDebugLine({ level: "info", text: `Auth middleware: ${authAction.name}`, depth: 0 });
        const authOk = await runFlow(project, authAction, options);
        if (!authOk) {
          studio.pushDebugLine({ level: "info", text: "Auth middleware rejected the request; handler skipped.", depth: 0 });
          return;
        }
      } else if (service.auth.type === "jwt") {
        const secretVar = project.elements.find((el): el is VariableElement => el.kind === "siteProperty" && el.id === service.auth.secrets.signingSecret);
        studio.pushDebugLine({ level: "info", text: `Auth middleware: JWT Bearer (${secretVar?.name ?? "missing secret"})`, depth: 0 });
      } else {
        studio.pushDebugLine({ level: "info", text: `Auth middleware: ${authLabel(service.auth.type, service.protocol)}`, depth: 0 });
      }
    }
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
