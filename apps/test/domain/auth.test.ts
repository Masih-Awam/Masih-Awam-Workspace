import { describe, expect, it } from "vitest";
import {
  CHECK_EMAIL_MESSAGES,
  isValidEmail,
  LOGIN_MESSAGES,
  loginOutcome,
  parseCheckEmailResponse,
  parseUser,
  SETUP_MESSAGES,
  setupOutcome,
  validateNewPassword,
} from "../../src/domain/auth";

describe("parseUser", () => {
  it("reads the /api/v1/me payload", () => {
    expect(parseUser({ email: "admin@masihawam.com", name: "Administrator" })).toEqual({
      email: "admin@masihawam.com",
      name: "Administrator",
    });
  });
  it("tolerates a missing name but not a missing email", () => {
    expect(parseUser({ email: "a@b.co" })).toEqual({ email: "a@b.co", name: "" });
    expect(parseUser({ name: "x" })).toBeNull();
    expect(parseUser({ email: "" })).toBeNull();
  });
  it("rejects anything that is not an object", () => {
    for (const value of [null, undefined, "a@b.co", 42, []]) expect(parseUser(value)).toBeNull();
  });
});

describe("loginOutcome", () => {
  it("maps the backend status to what the form shows", () => {
    expect(loginOutcome(204)).toBe("ok");
    expect(loginOutcome(200)).toBe("ok");
    expect(loginOutcome(401)).toBe("invalid");
    expect(loginOutcome(429)).toBe("limited");
    expect(loginOutcome(404)).toBe("wrongServer");
    expect(loginOutcome(405)).toBe("wrongServer");
    for (const status of [400, 403, 415, 500, 502]) expect(loginOutcome(status)).toBe("error");
  });
  it("has a message for every failure", () => {
    expect(LOGIN_MESSAGES.invalid).toMatch(/incorrect/i);
    expect(LOGIN_MESSAGES.limited).toMatch(/too many/i);
    expect(LOGIN_MESSAGES.wrongServer).toMatch(/8787/);
    expect(LOGIN_MESSAGES.error).toMatch(/backend/i);
  });
});

describe("email-first & initial setup domain rules", () => {
  it("validates email syntax", () => {
    expect(isValidEmail("admin@masihawam.com")).toBe(true);
    expect(isValidEmail(" user.name+1@sub.example.co ")).toBe(true);
    for (const bad of ["", "plain", "@domain.com", "a@", "a@localhost", "a@.com", "a@b.", "a@b..com", "a b@c.com", `${"a".repeat(251)}@b.co`]) {
      expect(isValidEmail(bad)).toBe(false);
    }
  });

  it("parses POST /api/v1/auth/check-email payloads", () => {
    expect(parseCheckEmailResponse({ email: "owner@example.com", setupRequired: true })).toEqual({
      email: "owner@example.com",
      setupRequired: true,
    });
    for (const bad of [null, undefined, "str", {}, { email: "", setupRequired: true }, { email: "a@b.co" }]) {
      expect(parseCheckEmailResponse(bad)).toBeNull();
    }
  });

  it("maps setup status codes and has messages for every failure", () => {
    expect(setupOutcome(204)).toBe("ok");
    expect(setupOutcome(201)).toBe("ok");
    expect(setupOutcome(400)).toBe("invalid");
    expect(setupOutcome(422)).toBe("invalid");
    expect(setupOutcome(409)).toBe("conflict");
    expect(setupOutcome(429)).toBe("limited");
    expect(setupOutcome(404)).toBe("wrongServer");
    expect(setupOutcome(405)).toBe("wrongServer");
    expect(setupOutcome(500)).toBe("error");
    expect(CHECK_EMAIL_MESSAGES.invalid).toMatch(/email/i);
    expect(SETUP_MESSAGES.conflict).toMatch(/already exists/i);
  });

  it("validates required password, max length, and confirmation match", () => {
    expect(validateNewPassword("", "")).toMatch(/enter a password/i);
    expect(validateNewPassword("short", "short")).toBeNull();
    expect(validateNewPassword("a".repeat(1025), "a".repeat(1025))).toMatch(/1024/i);
    expect(validateNewPassword("pass123", "")).toMatch(/confirm/i);
    expect(validateNewPassword("pass123", "other123")).toMatch(/do not match/i);
    expect(validateNewPassword("pass123", "pass123")).toBeNull();
  });
});
