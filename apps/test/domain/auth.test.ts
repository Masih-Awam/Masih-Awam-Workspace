import { describe, expect, it } from "vitest";
import { authErrorMessage, parseUser, safeReturnTo } from "@/domain/auth";

describe("parseUser", () => {
  it("parses a valid /me payload including optional sub and emailVerified", () => {
    expect(parseUser({ sub: "u-1", email: "ada@example.com", name: "Ada", emailVerified: true })).toEqual({
      sub: "u-1",
      email: "ada@example.com",
      name: "Ada",
      emailVerified: true,
    });
    expect(parseUser({ email: "ada@example.com" })).toEqual({ email: "ada@example.com", name: "" });
  });

  it("rejects malformed payloads", () => {
    expect(parseUser(null)).toBeNull();
    expect(parseUser({ name: "No Email" })).toBeNull();
    expect(parseUser({ email: "" })).toBeNull();
  });
});

describe("authErrorMessage", () => {
  it("maps known device pairing codes and falls back for unknown codes", () => {
    expect(authErrorMessage(null)).toBeNull();
    expect(authErrorMessage("")).toBeNull();
    expect(authErrorMessage("oidc_unavailable")).toContain("temporarily unavailable");
    expect(authErrorMessage("https_required")).toContain("HTTPS");
    expect(authErrorMessage("access_denied")).toContain("canceled or denied");
    expect(authErrorMessage("pairing_binding_invalid")).toContain("this browser");
    expect(authErrorMessage("retired_flow")).toContain("retired");
    expect(authErrorMessage("unknown_code")).toBe("Sign-in failed. Please try again.");
  });
});

describe("safeReturnTo", () => {
  it("allows valid app routes and blocks external or auth-loop targets", () => {
    expect(safeReturnTo("/projects/p1?tab=data")).toBe("/projects/p1?tab=data");
    expect(safeReturnTo("/oidc/authorize?client_id=x")).toBe("/oidc/authorize?client_id=x");
    expect(safeReturnTo("https://evil.example")).toBe("/projects");
    expect(safeReturnTo("//evil.example")).toBe("/projects");
    expect(safeReturnTo("/login")).toBe("/projects");
    expect(safeReturnTo("/api/v1/auth/callback")).toBe("/projects");
    expect(safeReturnTo("/api/v1/auth/device/start")).toBe("/projects");
  });
});
