export const CRYPTO_OPERATIONS = [
  "HashPassword",
  "VerifyPassword",
  "GenerateToken",
  "HashToken",
  "SignJWT",
  "VerifyJWT",
] as const;

export type CryptoOperation = (typeof CRYPTO_OPERATIONS)[number];

export const PASSWORD_ALGORITHMS = ["argon2id", "bcrypt"] as const;
export type PasswordAlgorithm = (typeof PASSWORD_ALGORITHMS)[number];

export function isCryptoOperation(value: string): value is CryptoOperation {
  return (CRYPTO_OPERATIONS as readonly string[]).includes(value);
}

export function isPasswordAlgorithm(value: string): value is PasswordAlgorithm {
  return (PASSWORD_ALGORITHMS as readonly string[]).includes(value);
}

export interface CryptoRequest {
  operation: CryptoOperation;
  algorithm?: PasswordAlgorithm;
  input?: string;
  hash?: string;
  bytes?: number;
  payload?: Record<string, unknown>;
  secret?: string;
  expiresIn?: number;
  signal?: AbortSignal;
}

export type CryptoResult =
  | {
      ok: true;
      hash?: string;
      valid?: boolean;
      token?: string;
      payload?: Record<string, unknown> | null;
    }
  | { ok: false; message: string };

export type CryptoExecutor = (request: CryptoRequest) => Promise<CryptoResult>;
