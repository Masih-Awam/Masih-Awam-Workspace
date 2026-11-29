export const LOG_SEVERITIES = ["DEBUG", "INFO", "WARN", "ERROR"] as const;
export type LogSeverity = (typeof LOG_SEVERITIES)[number];

export function isLogSeverity(value: unknown): value is LogSeverity {
  return LOG_SEVERITIES.some((severity) => severity === value);
}

export interface LogAttributeExpression {
  key: string;
  expression: string;
}

export function readLogAttributes(value: string | undefined): LogAttributeExpression[] | null {
  if (!value) return [];
  try {
    const entries: unknown = JSON.parse(value);
    if (!Array.isArray(entries) || !entries.every((entry): entry is LogAttributeExpression =>
      entry !== null && typeof entry === "object" && typeof entry.key === "string" && typeof entry.expression === "string")) return null;
    return entries;
  } catch {
    return null;
  }
}

export function validLogAttributes(entries: LogAttributeExpression[]): boolean {
  const keys = entries.map((entry) => entry.key.trim());
  return new Set(keys).size === keys.length && entries.every((entry, index) => keys[index] !== "" && entry.expression.trim() !== "");
}

export type TelemetryAttributes = Record<string, string | number | boolean>;

export interface FlowLog {
  body: string;
  severity: LogSeverity;
  attributes?: TelemetryAttributes;
  eventName?: string;
}

export interface SpanOutcome {
  attributes?: TelemetryAttributes;
  errorType?: string;
}

export interface FlowSpan {
  child(name: string, attributes: TelemetryAttributes, kind?: "client"): FlowSpan;
  log(record: FlowLog): void;
  end(outcome?: SpanOutcome): void;
}

export interface FlowTelemetry {
  start(name: string, attributes: TelemetryAttributes): FlowSpan;
}

const HTTP_METHODS = new Set(["CONNECT", "DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE"]);

export function errorType(error: unknown): string {
  return error instanceof Error ? (error.name === "Error" ? error.constructor.name : error.name) : "unknown";
}

/** Describe each HTTP exchange without copying request headers, URL paths, query values or bodies. */
export function traceHttp(fetcher: typeof fetch, parent: FlowSpan, signal?: AbortSignal): typeof fetch {
  return async (input, init) => {
    const request = input instanceof Request ? input : undefined;
    const attributes: TelemetryAttributes = {};
    const rawMethod = init?.method ?? request?.method ?? "GET";
    const method = HTTP_METHODS.has(rawMethod) ? rawMethod : "_OTHER";
    attributes["http.request.method"] = method;
    try {
      const url = new URL(request?.url ?? String(input));
      attributes["server.address"] = url.hostname;
      attributes["url.scheme"] = url.protocol.slice(0, -1);
      if (url.port) attributes["server.port"] = Number(url.port);
    } catch {
      // Let fetch handle invalid or relative URLs.
    }
    const span = parent.child(method === "_OTHER" ? "HTTP" : method, attributes, "client");
    try {
      const response = await fetcher(input, init);
      span.end({
        attributes: response.status > 0 ? { "http.response.status_code": response.status } : undefined,
        errorType: response.status >= 400 ? String(response.status) : undefined,
      });
      return response;
    } catch (error) {
      span.end({ errorType: signal?.aborted ? undefined : errorType(error) });
      throw error;
    }
  };
}
