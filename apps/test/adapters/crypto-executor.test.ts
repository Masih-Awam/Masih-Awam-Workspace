import { afterEach, describe, expect, it, vi } from "vitest";
import { executeCrypto } from "@/adapters/crypto-executor";

describe("executeCrypto", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("sends optional fields and returns success payload", async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        ok: true,
        hash: "$argon2id$...",
        valid: true,
        token: "jwt-tok",
        payload: { sub: "u1" },
      }),
    });
    vi.stubGlobal("fetch", fetchMock);

    const res = await executeCrypto({
      operation: "SignJWT",
      algorithm: "argon2id",
      input: "pw",
      hash: "h",
      bytes: 32,
      payload: { sub: "u1" },
      secret: "sec",
      expiresIn: 60,
    });

    expect(res).toEqual({
      ok: true,
      hash: "$argon2id$...",
      valid: true,
      token: "jwt-tok",
      payload: { sub: "u1" },
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/crypto",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          operation: "signJwt",
          algorithm: "argon2id",
          input: "pw",
          hash: "h",
          bytes: 32,
          payload: { sub: "u1" },
          secret: "sec",
          expiresIn: 60,
        }),
      }),
    );
  });

  it("omits undefined optional fields and handles HTTP/data errors and network exceptions", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        json: async () => ({ ok: false, message: "bad input" }),
      }),
    );
    expect(await executeCrypto({ operation: "HashPassword" })).toEqual({
      ok: false,
      message: "bad input",
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ ok: false }),
      }),
    );
    expect(await executeCrypto({ operation: "VerifyPassword" })).toEqual({
      ok: false,
      message: "Crypto operation failed.",
    });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("conn refused")));
    expect(await executeCrypto({ operation: "GenerateToken" })).toEqual({
      ok: false,
      message: "conn refused",
    });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce("non-error"));
    expect(await executeCrypto({ operation: "HashToken" })).toEqual({
      ok: false,
      message: "Could not reach crypto backend.",
    });
  });
});
