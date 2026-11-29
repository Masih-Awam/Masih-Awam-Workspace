import { ROOT_CONTEXT, SeverityNumber, SpanKind, SpanStatusCode, trace, type Context, type Logger, type Tracer } from "@opentelemetry/api";
import { OTLPLogExporter } from "@opentelemetry/exporter-logs-otlp-proto";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-proto";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { BatchLogRecordProcessor, LoggerProvider } from "@opentelemetry/sdk-logs";
import { BatchSpanProcessor, TracerProvider } from "@opentelemetry/sdk-trace";
import type { FlowSpan, FlowTelemetry, LogSeverity, TelemetryAttributes } from "@/domain/flow-telemetry";

const SCOPE = "masih-awam-workspace.flow";
const SEVERITY_NUMBERS: Record<LogSeverity, SeverityNumber> = {
  DEBUG: SeverityNumber.DEBUG,
  INFO: SeverityNumber.INFO,
  WARN: SeverityNumber.WARN,
  ERROR: SeverityNumber.ERROR,
};

/** Threads span context explicitly so logs and child spans stay correlated across browser awaits. */
export function createFlowTelemetry(tracer: Tracer, logger: Logger): FlowTelemetry {
  const start = (name: string, attributes: TelemetryAttributes, parent: Context, kind?: "client"): FlowSpan => {
    const span = tracer.startSpan(name, { attributes, kind: kind === "client" ? SpanKind.CLIENT : SpanKind.INTERNAL }, parent);
    const context = trace.setSpan(parent, span);
    return {
      child: (childName, childAttributes, childKind) => start(childName, childAttributes, context, childKind),
      log: ({ body, severity, attributes, eventName }) => logger.emit({
        body,
        context,
        eventName,
        timestamp: Date.now(),
        severityText: severity,
        severityNumber: SEVERITY_NUMBERS[severity],
        attributes,
      }),
      end: (outcome) => {
        if (outcome?.attributes) span.setAttributes(outcome.attributes);
        if (outcome?.errorType) {
          span.setAttribute("error.type", outcome.errorType);
          span.setStatus({ code: SpanStatusCode.ERROR });
        }
        span.end();
      },
    };
  };
  return { start: (name, attributes) => start(name, attributes, ROOT_CONTEXT) };
}

export function createOtlpTelemetry(endpoint: string) {
  const base = new URL(endpoint);
  const loopback = ["localhost", "127.0.0.1", "[::1]"].includes(base.hostname);
  if ((base.protocol !== "https:" && !(base.protocol === "http:" && loopback)) || base.username || base.password || base.search || base.hash) {
    throw new Error("Use an HTTPS OTLP endpoint or a local HTTP Collector.");
  }
  const url = (signal: "logs" | "traces") => `${base.href.replace(/\/+$/, "")}/v1/${signal}`;
  const resource = resourceFromAttributes({
    "service.name": "masih-awam-workspace",
    "mawam.runtime": "editor",
  });
  const traces = new TracerProvider({
    resource,
    spanProcessors: [new BatchSpanProcessor({ exporter: new OTLPTraceExporter({ url: url("traces") }) })],
  });
  const logs = new LoggerProvider({
    resource,
    processors: [new BatchLogRecordProcessor({ exporter: new OTLPLogExporter({ url: url("logs") }) })],
  });
  return {
    telemetry: createFlowTelemetry(traces.getTracer(SCOPE), logs.getLogger(SCOPE)),
    forceFlush: async () => { await Promise.all([traces.forceFlush(), logs.forceFlush()]); },
    shutdown: async () => { await Promise.all([traces.shutdown(), logs.shutdown()]); },
  };
}
