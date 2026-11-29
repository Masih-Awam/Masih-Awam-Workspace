/** Registered HTTP statuses supported by the simulator. */
export const HTTP_STATUSES: Record<number, string> = {
  100: "Continue", 102: "Processing", 103: "Early Hints",
  200: "OK", 201: "Created", 202: "Accepted", 203: "Non-Authoritative Information", 204: "No Content", 205: "Reset Content", 206: "Partial Content", 207: "Multi-Status", 208: "Already Reported", 226: "IM Used",
  300: "Multiple Choices", 301: "Moved Permanently", 302: "Found", 303: "See Other", 304: "Not Modified", 307: "Temporary Redirect", 308: "Permanent Redirect",
  400: "Bad Request", 401: "Unauthorized", 402: "Payment Required", 403: "Forbidden", 404: "Not Found", 405: "Method Not Allowed", 406: "Not Acceptable", 407: "Proxy Authentication Required", 408: "Request Timeout", 409: "Conflict", 410: "Gone", 411: "Length Required", 412: "Precondition Failed", 413: "Content Too Large", 414: "URI Too Long", 415: "Unsupported Media Type", 416: "Range Not Satisfiable", 417: "Expectation Failed", 418: "I'm a teapot", 421: "Misdirected Request", 422: "Unprocessable Content", 423: "Locked", 424: "Failed Dependency", 425: "Too Early", 426: "Upgrade Required", 428: "Precondition Required", 429: "Too Many Requests", 431: "Request Header Fields Too Large", 451: "Unavailable For Legal Reasons", 500: "Internal Server Error", 501: "Not Implemented", 502: "Bad Gateway", 503: "Service Unavailable", 504: "Gateway Timeout", 505: "HTTP Version Not Supported", 506: "Variant Also Negotiates", 507: "Insufficient Storage", 508: "Loop Detected", 510: "Not Extended", 511: "Network Authentication Required",
};
export const statusesIn = (min: number, max: number) => Object.entries(HTTP_STATUSES).filter(([code]) => Number(code) >= min && Number(code) <= max).map(([code, title]) => ({ id: code, name: `${code} ${title}` }));
export const needsLocation = (status: number) => [301, 302, 303, 307, 308].includes(status);
export const forbidsBody = (status: number) => status < 200 || [204, 205, 304].includes(status);

export interface ValidationError { pointer: string; detail: string }
export const supportsValidationErrors = (status: number) => status === 400 || status === 422;
/** The fragment form of a JSON Pointer, as used for request content in RFC 9457. */
export function validPointer(value: string): boolean {
  if (!value.startsWith("#")) return false;
  try {
    const pointer = decodeURIComponent(value.slice(1));
    return (pointer === "" || pointer.startsWith("/")) && !/~(?![01])/u.test(pointer);
  } catch { return false; }
}
export function readValidationErrors(value: string | undefined): ValidationError[] | null {
  if (!value) return [];
  try {
    const parsed: unknown = JSON.parse(value);
    if (!Array.isArray(parsed) || !parsed.every((entry) => entry && typeof entry === "object" && typeof entry.pointer === "string" && typeof entry.detail === "string")) return null;
    return parsed.map(({ pointer, detail }) => ({ pointer, detail }));
  } catch { return null; }
}
export function validValidationErrors(errors: ValidationError[]): boolean {
  return errors.every((entry) => validPointer(entry.pointer) && entry.detail.trim().length > 0);
}
