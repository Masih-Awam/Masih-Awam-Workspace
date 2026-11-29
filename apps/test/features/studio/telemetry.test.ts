import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { SeverityNumber, SpanKind, SpanStatusCode } from "@opentelemetry/api";
import { InMemoryLogRecordExporter, LoggerProvider, SimpleLogRecordProcessor } from "@opentelemetry/sdk-logs";
import { InMemorySpanExporter, SimpleSpanProcessor, TracerProvider } from "@opentelemetry/sdk-trace";
import { afterEach, describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../../src/domain/factories";
import { insertOnEdge, patchNode, placeNode } from "../../../src/domain/flow";
import type { ExternalServiceElement, RepositoryActionElement, ServerActionElement } from "../../../src/domain/model";
import { runFlow, type RunLine } from "../../../src/domain/run";
import { validateProject } from "../../../src/domain/validate";
import { createFlowTelemetry, createOtlpTelemetry } from "../../../src/features/studio/telemetry";

const project = () => createProject({ name: "Invoice", description: "", kind: "backend", stackId: "go", colorId: "blue" });

function withNode<T extends ExternalServiceElement | RepositoryActionElement | ServerActionElement>(
  flow: T,
  type: "log" | "raiseException" | "callExternalService" | "runRepositoryAction",
  props: Record<string, string>,
): T {
  const placed = insertOnEdge(flow, flow.edges[0].id, type, 0, 0);
  return patchNode(placed, placed.nodes.at(-1)!.id, { props });
}

function upstreamFlow(): ExternalServiceElement {
  const service = buildElement("externalService", "HttpStatusProbe") as ExternalServiceElement;
  return {
    ...placeNode(service, "restService", 0, 0, service.edges[0].id),
    address: "https://upstream.example",
    operations: [{
      id: "get", name: "GetStatus", route: "/private-value", httpMethod: "GET", actionId: "",
      params: [{ id: "q", name: "ticket", in: "query", dataType: "text", required: false, value: '"secret-query"' }],
    }],
  };
}

function memoryTelemetry() {
  const logs = new InMemoryLogRecordExporter();
  const spans = new InMemorySpanExporter();
  const logProvider = new LoggerProvider({ processors: [new SimpleLogRecordProcessor({ exporter: logs })] });
  const tracerProvider = new TracerProvider({ spanProcessors: [new SimpleSpanProcessor({ exporter: spans })] });
  const cleanup = () => Promise.all([logProvider.shutdown(), tracerProvider.shutdown()]);
  return { telemetry: createFlowTelemetry(tracerProvider.getTracer("test"), logProvider.getLogger("test")), logs, spans, cleanup };
}

let shutdown: (() => Promise<unknown>) | undefined;
afterEach(async () => {
  await shutdown?.();
  shutdown = undefined;
});

describe("flow telemetry", () => {
  it.each([["WARN", SeverityNumber.WARN], ["", SeverityNumber.INFO]] as const)(
    "exports explicit messages with typed attributes and trace context (%s)",
    async (severity, severityNumber) => {
      const p = project();
      const flow = withNode(buildElement("serverAction", "ApproveInvoice") as ServerActionElement, "log", {
        message: '"Invoice approved"',
        severity,
        attributes: JSON.stringify([
          { key: "invoice.attempt", expression: "1 + 2" },
          { key: "invoice.approved", expression: "True" },
        ]),
      });
      const { telemetry, logs, spans, cleanup } = memoryTelemetry();
      shutdown = cleanup;
      const lines: RunLine[] = [];
      expect(await runFlow(p, flow, { telemetry, onLine: (line) => lines.push(line) })).toBe(true);
      const [record] = logs.getFinishedLogRecords();
      const execution = spans.getFinishedSpans().find((span) => span.name === "flow.action")!;
      expect(logs.getFinishedLogRecords()).toHaveLength(1);
      expect(record).toMatchObject({
        body: "Invoice approved", severityNumber, severityText: severity || "INFO",
        attributes: { "invoice.attempt": 3, "invoice.approved": true, "mawam.flow.name": "ApproveInvoice" },
        spanContext: execution.spanContext(),
      });
      expect(record.hrTime[0]).toBeGreaterThan(0);
      expect(lines.find((line) => line.level === "log")).toMatchObject({ severity: severity || "INFO", text: "Invoice approved" });
    },
  );

  it("records a 503 once across nested flows and correlates the real HTTP span without exporting payloads", async () => {
    const p = project();
    const service = upstreamFlow();
    const repository = withNode(buildElement("repositoryAction", "Storage") as RepositoryActionElement, "callExternalService", {
      serviceId: service.id, operationId: "get",
    });
    const logic = withNode(buildElement("serverAction", "Act") as ServerActionElement, "runRepositoryAction", { actionId: repository.id });
    p.elements.push(service, repository, logic);
    const { telemetry, logs, spans, cleanup } = memoryTelemetry();
    shutdown = cleanup;
    const lines: RunLine[] = [];
    const fetcher: typeof fetch = async (url) => {
      expect(String(url)).toBe("https://upstream.example/private-value?ticket=secret-query");
      return new Response("private body", { status: 503 });
    };
    expect(await runFlow(p, logic, { telemetry, fetch: fetcher, onLine: (line) => lines.push(line) })).toBe(false);
    expect(lines.some((line) => line.level === "error" && line.detail === "private body")).toBe(true);
    expect(lines.some((line) => line.text === "HTTP 503 Service Unavailable")).toBe(true);
    const [record] = logs.getFinishedLogRecords();
    expect(logs.getFinishedLogRecords()).toHaveLength(1);
    const finished = spans.getFinishedSpans();
    expect(finished).toHaveLength(5);
    const root = finished.find((span) => span.name === "flow.run")!;
    const client = finished.find((span) => span.kind === SpanKind.CLIENT)!;
    expect(record).toMatchObject({
      eventName: "mawam.flow.upstream_error", severityNumber: SeverityNumber.ERROR, spanContext: root.spanContext(),
      attributes: { "mawam.flow.response.status_code": 503, "mawam.upstream.response.status_code": 503, "error.type": "503" },
    });
    expect(record.attributes).not.toHaveProperty("exception.type");
    expect(client.status.code).toBe(SpanStatusCode.ERROR);
    expect(client.spanContext().traceId).toBe(root.spanContext().traceId);
    expect(client.attributes).toMatchObject({
      "http.request.method": "GET", "http.response.status_code": 503, "server.address": "upstream.example", "error.type": "503",
    });
    const exported = JSON.stringify([record.body, record.attributes, ...finished.map((span) => span.attributes)]);
    expect(exported).not.toMatch(/private body|private-value|secret-query/);
  });

  it("keeps the original exception in the Debugger and exports one classified timeout", async () => {
    const service = upstreamFlow();
    const { telemetry, logs, spans, cleanup } = memoryTelemetry();
    shutdown = cleanup;
    const lines: RunLine[] = [];
    const fetcher: typeof fetch = async () => { throw new DOMException("Private timeout detail", "TimeoutError"); };
    expect(await runFlow(project(), service, { telemetry, fetch: fetcher, onLine: (line) => lines.push(line) })).toBe(false);
    expect(lines.at(-1)?.text).toBe("Private timeout detail");
    const [record] = logs.getFinishedLogRecords();
    expect(logs.getFinishedLogRecords()).toHaveLength(1);
    expect(record).toMatchObject({
      eventName: "mawam.flow.exception",
      attributes: { "exception.type": "UpstreamError", "mawam.flow.response.status_code": 504, "error.type": "timeout" },
    });
    expect(record.attributes).not.toHaveProperty("exception.message");
    expect(spans.getFinishedSpans().find((span) => span.kind === SpanKind.CLIENT)?.attributes["error.type"]).toBe("TimeoutError");
  });

  it("keeps a normal Logic 422 and user cancellation out of the automatic error log", async () => {
    const p = project();
    const flow = withNode(buildElement("serverAction", "Validate") as ServerActionElement, "raiseException", { status: "422" });
    const { telemetry, logs, spans, cleanup } = memoryTelemetry();
    shutdown = cleanup;
    expect(await runFlow(p, flow, { telemetry, onLine: () => {} })).toBe(false);
    const controller = new AbortController();
    const service = upstreamFlow();
    const fetcher: typeof fetch = async () => {
      controller.abort();
      throw controller.signal.reason;
    };
    expect(await runFlow(p, service, { telemetry, fetch: fetcher, signal: controller.signal, onLine: () => {} })).toBe(false);
    expect(logs.getFinishedLogRecords()).toEqual([]);
    expect(spans.getFinishedSpans().every((span) => span.status.code === SpanStatusCode.UNSET)).toBe(true);
    expect(spans.getFinishedSpans().some((span) => span.attributes["mawam.flow.response.status_code"] === 422)).toBe(true);
  });

  it("validates incomplete or duplicate log attributes in the editor", () => {
    const p = project();
    const flow = withNode(buildElement("serverAction", "ApproveInvoice") as ServerActionElement, "log", {
      message: '"Invoice approved"',
      attributes: JSON.stringify([
        { key: "invoice.id", expression: "1" },
        { key: " invoice.id ", expression: "" },
      ]),
    });
    p.elements.push(flow);
    expect(validateProject(p).some((issue) => issue.id.endsWith(":log-attributes"))).toBe(true);
  });

  it("exports OTLP/HTTP protobuf to the configured logs and traces routes", async () => {
    const requests: { path?: string; method?: string; type?: string; payload: Buffer }[] = [];
    const server = createServer(async (req, res) => {
      const chunks: Buffer[] = [];
      for await (const chunk of req) chunks.push(Buffer.from(chunk));
      requests.push({ path: req.url, method: req.method, type: req.headers["content-type"], payload: Buffer.concat(chunks) });
      res.writeHead(200, { "Content-Type": "application/x-protobuf" }).end();
    });
    await new Promise<void>((resolve, reject) => server.once("error", reject).listen(0, "127.0.0.1", resolve));
    const provider = createOtlpTelemetry(`http://127.0.0.1:${(server.address() as AddressInfo).port}/collector/`);
    shutdown = async () => {
      try {
        await provider.shutdown();
      } finally {
        await new Promise<void>((resolve, reject) => server.close((error) => error ? reject(error) : resolve()));
      }
    };
    const span = provider.telemetry.start("flow.run", {});
    span.log({ body: "confirmed-otlp-log", severity: "INFO" });
    span.end();
    await provider.forceFlush();
    expect(requests).toHaveLength(2);
    for (const signal of ["logs", "traces"]) {
      const request = requests.find((entry) => entry.path === `/collector/v1/${signal}`)!;
      expect(request).toMatchObject({ method: "POST", type: "application/x-protobuf" });
      expect(request.payload.includes(signal === "logs" ? "confirmed-otlp-log" : "flow.run")).toBe(true);
    }
  });
});
