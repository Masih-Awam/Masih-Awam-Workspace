import type { CryptoExecutor, CryptoRequest, CryptoResult } from "@/domain/crypto";

/**
 * Executes a Crypto node operation on the workspace backend (`/api/v1/crypto`) so Argon2id, Bcrypt,
 * CSPRNG tokens, SHA-256 hashes, and HS256 JWT signing/verification run in Go rather than the browser.
 */
export const executeCrypto: CryptoExecutor = async (request: CryptoRequest): Promise<CryptoResult> => {
  const opMap: Record<CryptoRequest["operation"], string> = {
    HashPassword: "hashPassword",
    VerifyPassword: "verifyPassword",
    GenerateToken: "generateToken",
    HashToken: "hashToken",
    SignJWT: "signJwt",
    VerifyJWT: "verifyJwt",
  };
  try {
    const response = await fetch("/api/v1/crypto", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      signal: request.signal,
      body: JSON.stringify({
        operation: opMap[request.operation],
        ...(request.algorithm ? { algorithm: request.algorithm } : {}),
        ...(request.input !== undefined ? { input: request.input } : {}),
        ...(request.hash !== undefined ? { hash: request.hash } : {}),
        ...(request.bytes !== undefined ? { bytes: request.bytes } : {}),
        ...(request.payload !== undefined ? { payload: request.payload } : {}),
        ...(request.secret !== undefined ? { secret: request.secret } : {}),
        ...(request.expiresIn !== undefined ? { expiresIn: request.expiresIn } : {}),
      }),
    });
    const data = (await response.json()) as {
      ok?: boolean;
      message?: string;
      hash?: string;
      valid?: boolean;
      token?: string;
      payload?: Record<string, unknown> | null;
    };
    if (!response.ok || !data.ok) {
      return { ok: false, message: data.message || "Crypto operation failed." };
    }
    return {
      ok: true,
      hash: data.hash,
      valid: data.valid,
      token: data.token,
      payload: data.payload,
    };
  } catch (error) {
    return { ok: false, message: error instanceof Error ? error.message : "Could not reach crypto backend." };
  }
};
