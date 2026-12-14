import { describe, expect, it } from "vitest";
import { LOGIN_MESSAGES, loginOutcome, parseUser } from "../../src/domain/auth";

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
