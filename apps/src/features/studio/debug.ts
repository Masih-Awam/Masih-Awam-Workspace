import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import type { FlowTelemetry } from "@/domain/flow-telemetry";
import { isUiElement, type ExposedServiceElement, type FlowElement, type ServerActionElement, type ServiceOperation, type UiElement, type VariableElement } from "@/domain/model";
import { TraceRecorder, formatDurationMs } from "@/domain/profiler";
import type { Project } from "@/domain/project";
import { runFlow, runLifecycle } from "@/domain/run";
import { needsInputPrompt } from "@/domain/run-inputs";
import { authLabel, protocolOf } from "@/domain/services";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";

let running: AbortController | null = null;
let telemetry: Promise<FlowTelemetry> | undefined;
const endpoint: string | undefined = import.meta.env.VITE_OTEL_EXPORTER_OTLP_ENDPOINT?.trim();

function loadTelemetry(): Promise<FlowTelemetry> | undefined {
  if (!endpoint) return;
  telemetry ??= import("./telemetry").then(({ createOtlpTelemetry }) => createOtlpTelemetry(endpoint).telemetry);
  return telemetry;
}

export interface RunInputsPayload {
  inputs?: Record<string, unknown>;
  authInputs?: Record<string, unknown>;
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
  supplied?: RunInputsPayload,
): Promise<void> {
  if (running) return;
  const studio = useStudioStore.getState();
  const request = {
    projectId: project.id,
    actionId: action.id,
    operationId,
    handlerContext: handlerContext ? { serviceId: handlerContext.service.id, operationId: handlerContext.operation.id } : undefined,
  };
  if (supplied === undefined && needsInputPrompt(project, action, handlerContext)) {
    studio.openRunDialog(request);
    return;
  }
  studio.setLastRunRequest(request);
  const role = studio.projectId === project.id && project.elements.find(
    (element) => element.kind === "role" && element.id === studio.debugRoleId,
  );
  const profiler = new TraceRecorder();
  const traceTitle = handlerContext
    ? `${handlerContext.operation.httpMethod} ${handlerContext.service.address}${handlerContext.operation.route}`
    : action.name;
  studio.startDebug(traceTitle);
  if (role) studio.pushDebugLine({ level: "info", text: `Simulated role: ${role.name}`, depth: 0 });
  running = new AbortController();
  try {
    const exporter = await loadTelemetry()?.catch(() => {
      telemetry = undefined;
      studio.pushDebugLine({ level: "info", text: "OpenTelemetry could not start. Check the OTLP endpoint configuration.", depth: 0 });
      return undefined;
    });
    const options = {
      onLine: studio.pushDebugLine,
      signal: running.signal,
      operationId,
      telemetry: exporter,
      roleIds: role ? [role.id] : [],
      projects: useProjectsStore.getState().projects,
      runEntityAction: executeEntityAction,
      runQuery: executeQuery,
      runCrypto: executeCrypto,
      profiler,
    };
    if (handlerContext) {
      const { service, operation } = handlerContext;
      const def = protocolOf(service.protocol);
      const routeLabel = def.usesHttpMethod ? `${operation.httpMethod} ${service.address}${operation.route}` : `${service.address}${operation.route}`;
      const handlerSpanId = profiler.startSpan({
        parentId: null,
        name: routeLabel,
        kind: "handler",
        actionName: service.name,
        depth: 0,
      });
      studio.pushDebugLine({ level: "info", text: `Handler: ${routeLabel}`, depth: 0 });
      let handlerStatus: "ok" | "error" = "ok";
      try {
        if (service.auth.type === "none") {
          studio.pushDebugLine({ level: "info", text: "Auth: None (public service)", depth: 0 });
        } else if (operation.allowAnonymous) {
          studio.pushDebugLine({ level: "info", text: `Auth: Public (skips ${authLabel(service.auth.type, service.protocol)})`, depth: 0 });
        } else if (service.auth.type === "action") {
          const authAction = project.elements.find((el): el is ServerActionElement => el.kind === "serverAction" && el.id === service.auth.authActionId);
          if (!authAction) {
            handlerStatus = "error";
            studio.pushDebugLine({ level: "error", text: "Auth middleware Server Action is missing.", depth: 0 });
            return;
          }
          const authSpanId = profiler.startSpan({
            parentId: handlerSpanId,
            name: `Auth: ${authAction.name}`,
            kind: "auth",
            actionName: service.name,
            depth: 1,
          });
          studio.pushDebugLine({ level: "info", text: `Auth middleware: ${authAction.name}`, depth: 0 });
          const authOk = await runFlow(project, authAction, { ...options, inputs: supplied?.authInputs, parentSpanId: authSpanId });
          profiler.endSpan(authSpanId, { status: authOk ? "ok" : "error" });
          if (!authOk) {
            handlerStatus = "error";
            studio.pushDebugLine({ level: "info", text: "Auth middleware rejected the request; handler skipped.", depth: 0 });
            return;
          }
        } else if (service.auth.type === "jwt") {
          const secretVar = project.elements.find((el): el is VariableElement => el.kind === "siteProperty" && el.id === service.auth.secrets.signingSecret);
          studio.pushDebugLine({ level: "info", text: `Auth middleware: JWT Bearer (${secretVar?.name ?? "missing secret"})`, depth: 0 });
        } else {
          studio.pushDebugLine({ level: "info", text: `Auth middleware: ${authLabel(service.auth.type, service.protocol)}`, depth: 0 });
        }
        const ok = isUiElement(action)
          ? await runLifecycle(project, action, { ...options, inputs: supplied?.inputs, parentSpanId: handlerSpanId })
          : await runFlow(project, action, { ...options, inputs: supplied?.inputs, parentSpanId: handlerSpanId });
        if (!ok) handlerStatus = "error";
      } finally {
        profiler.endSpan(handlerSpanId, { status: handlerStatus });
      }
    } else {
      // A screen or block runs what its lifecycle events run, in order; anything else is a flow.
      if (isUiElement(action)) await runLifecycle(project, action, { ...options, inputs: supplied?.inputs });
      else await runFlow(project, action, { ...options, inputs: supplied?.inputs });
    }
  } finally {
    const report = profiler.finish(traceTitle);
    const s = useStudioStore.getState();
    s.setDebugTrace(report);
    s.pushDebugLine({
      level: "info",
      text: `Profile: ${formatDurationMs(report.totalMs)} total · ${report.summary.dbCount} DB (${formatDurationMs(report.summary.dbMs)}, ${report.summary.dbPct}%)${report.findings.length > 0 ? ` · ${report.findings.length} finding(s)` : ""}`,
      depth: 0,
      durationMs: Math.round(report.totalMs),
    });
    running = null;
    s.finishDebug();
  }
}

export function stopRun(): void {
  running?.abort();
}
