import type { DbEngineId } from "./database";

export type SslSlot = "ca" | "cert" | "key" | "wallet";
export type SslExtra = "trustServerCertificate" | "hostNameInCertificate" | "serverDn";
export type SslField = "sslCa" | "sslCert" | "sslKey" | "sslWallet";

export interface CertFile {
  name: string;
  content: string;
}

export interface SslSettings {
  /** Engine-specific mode id, the first mode of each engine means "no encryption". */
  mode: string;
  files: Partial<Record<SslSlot, CertFile>>;
  trustServerCertificate: boolean;
  hostNameInCertificate: string;
  serverDn: string;
}

export interface SslModeDef {
  id: string;
  label: string;
  hint: string;
  slots: readonly { slot: SslSlot; required: boolean }[];
  extras: readonly SslExtra[];
}

const CLIENT_CERT = [
  { slot: "cert", required: false },
  { slot: "key", required: false },
] as const;

const CA_REQUIRED = { slot: "ca", required: true } as const;

const POSTGRES_MODES: readonly SslModeDef[] = [
  { id: "disable", label: "Disable", hint: "No encryption.", slots: [], extras: [] },
  {
    id: "allow",
    label: "Allow",
    hint: "Tries an unencrypted connection first and encrypts only if the server requires it.",
    slots: CLIENT_CERT,
    extras: [],
  },
  {
    id: "prefer",
    label: "Prefer",
    hint: "Encrypts when the server supports it. This is the libpq default.",
    slots: CLIENT_CERT,
    extras: [],
  },
  {
    id: "require",
    label: "Require",
    hint: "Always encrypted, but the server certificate is not checked.",
    slots: CLIENT_CERT,
    extras: [],
  },
  {
    id: "verify-ca",
    label: "Verify CA",
    hint: "Encrypted, and the server certificate must chain to the CA you provide.",
    slots: [CA_REQUIRED, ...CLIENT_CERT],
    extras: [],
  },
  {
    id: "verify-full",
    label: "Verify full",
    hint: "Also checks that the host name matches the certificate. Recommended.",
    slots: [CA_REQUIRED, ...CLIENT_CERT],
    extras: [],
  },
];

const MYSQL_MODES: readonly SslModeDef[] = [
  { id: "DISABLED", label: "Disabled", hint: "No encryption.", slots: [], extras: [] },
  {
    id: "PREFERRED",
    label: "Preferred",
    hint: "Encrypts when the server supports it. This is the MySQL default.",
    slots: CLIENT_CERT,
    extras: [],
  },
  {
    id: "REQUIRED",
    label: "Required",
    hint: "Fails if an encrypted connection cannot be made. The certificate is not checked.",
    slots: CLIENT_CERT,
    extras: [],
  },
  {
    id: "VERIFY_CA",
    label: "Verify CA",
    hint: "Encrypted, and the server certificate must be valid for the CA you provide.",
    slots: [CA_REQUIRED, ...CLIENT_CERT],
    extras: [],
  },
  {
    id: "VERIFY_IDENTITY",
    label: "Verify identity",
    hint: "Also checks the host name. The strictest option.",
    slots: [CA_REQUIRED, ...CLIENT_CERT],
    extras: [],
  },
];

const SQLSERVER_MODES: readonly SslModeDef[] = [
  {
    id: "optional",
    label: "Optional",
    hint: "Encrypt=false. Encrypts only if the server forces it.",
    slots: [],
    extras: [],
  },
  {
    id: "mandatory",
    label: "Mandatory",
    hint: "Encrypt=true. Trust the server certificate, or provide the CA that signed it.",
    slots: [{ slot: "ca", required: false }],
    extras: ["trustServerCertificate", "hostNameInCertificate"],
  },
  {
    id: "strict",
    label: "Strict (SQL Server 2022 or later)",
    hint: "Encrypt=strict. The certificate is always validated, so Trust server certificate is ignored.",
    slots: [{ slot: "ca", required: false }],
    extras: ["hostNameInCertificate"],
  },
];

const ORACLE_MODES: readonly SslModeDef[] = [
  { id: "tcp", label: "TCP (no encryption)", hint: "Plain connection.", slots: [], extras: [] },
  {
    id: "tcps",
    label: "TCPS (TLS)",
    hint: "Encrypted. Add a wallet if the server needs a client certificate or your own CA.",
    slots: [{ slot: "wallet", required: false }],
    extras: [],
  },
  {
    id: "tcps-dn",
    label: "TCPS and verify server DN",
    hint: "Encrypted, and the server certificate name must match the host (ssl_server_dn_match).",
    slots: [{ slot: "wallet", required: false }],
    extras: ["serverDn"],
  },
];

// SQLite is a local file, so there is nothing to encrypt in transit.
const SQLITE_MODES: readonly SslModeDef[] = [
  { id: "none", label: "None", hint: "SQLite reads a local file.", slots: [], extras: [] },
];

export const SSL_MODES: Record<DbEngineId, readonly SslModeDef[]> = {
  sqlite: SQLITE_MODES,
  postgres: POSTGRES_MODES,
  mysql: MYSQL_MODES,
  // MariaDB reuses the MySQL options; its own option names were not checked separately.
  mariadb: MYSQL_MODES,
  sqlserver: SQLSERVER_MODES,
  oracle: ORACLE_MODES,
};

export const SLOT_LABELS: Record<SslSlot, string> = {
  ca: "CA certificate",
  cert: "Client certificate",
  key: "Client private key",
  wallet: "Wallet",
};

/** Slots holding private key material, which is never stored with the project. */
export const SECRET_SLOTS: readonly SslSlot[] = ["key", "wallet"];

export const EXTRA_LABELS: Record<SslExtra, string> = {
  trustServerCertificate: "Trust server certificate",
  hostNameInCertificate: "Host name in certificate",
  serverDn: "Server certificate DN",
};

export function sslModesFor(engine: DbEngineId): readonly SslModeDef[] {
  return SSL_MODES[engine];
}

export function sslModeDef(engine: DbEngineId, modeId: string): SslModeDef {
  const modes = SSL_MODES[engine];
  return modes.find((mode) => mode.id === modeId) ?? modes[0];
}

export function defaultSsl(engine: DbEngineId): SslSettings {
  return {
    mode: SSL_MODES[engine][0].id,
    files: {},
    trustServerCertificate: false,
    hostNameInCertificate: "",
    serverDn: "",
  };
}

export function isEncrypted(engine: DbEngineId, ssl: SslSettings): boolean {
  return SSL_MODES[engine][0].id !== ssl.mode;
}

const PEM_LIMIT = 64 * 1024;
const WALLET_LIMIT = 1024 * 1024;
const EXTENSIONS: Record<SslSlot, readonly string[]> = {
  ca: [".pem", ".crt", ".cer"],
  cert: [".pem", ".crt", ".cer"],
  key: [".pem", ".key"],
  wallet: [".sso", ".p12", ".pfx"],
};

export function acceptedExtensions(slot: SslSlot): readonly string[] {
  return EXTENSIONS[slot];
}

/** Returns an error message, or null when the chosen file can be used. */
export function validateCertFileMeta(slot: SslSlot, name: string, size: number): string | null {
  const lower = name.toLowerCase();
  if (!EXTENSIONS[slot].some((extension) => lower.endsWith(extension))) {
    return `Use a ${EXTENSIONS[slot].join(", ")} file.`;
  }
  const limit = slot === "wallet" ? WALLET_LIMIT : PEM_LIMIT;
  if (size > limit) return `The file must be ${limit / 1024} KB or smaller.`;
  return null;
}

/** Checks pasted or uploaded PEM text. Wallets are binary and are not checked here. */
export function validatePemContent(slot: SslSlot, content: string): string | null {
  if (slot === "wallet" || content.trim() === "") return null;
  const text = content.trim();
  if (slot === "key") {
    return /-----BEGIN [A-Z ]*PRIVATE KEY-----/.test(text) && /-----END [A-Z ]*PRIVATE KEY-----/.test(text)
      ? null
      : "This does not look like a PEM private key.";
  }
  return /-----BEGIN CERTIFICATE-----/.test(text) && /-----END CERTIFICATE-----/.test(text)
    ? null
    : "This does not look like a PEM certificate.";
}

const FIELD_OF_SLOT: Record<SslSlot, SslField> = {
  ca: "sslCa",
  cert: "sslCert",
  key: "sslKey",
  wallet: "sslWallet",
};

export function validateSsl(engine: DbEngineId, ssl: SslSettings): Partial<Record<SslField, string>> {
  const errors: Partial<Record<SslField, string>> = {};
  const mode = sslModeDef(engine, ssl.mode);
  for (const { slot, required } of mode.slots) {
    const file = ssl.files[slot];
    if (required && !file) errors[FIELD_OF_SLOT[slot]] = `${SLOT_LABELS[slot]} is required for this mode.`;
    else if (file) {
      const problem = validatePemContent(slot, file.content);
      if (problem) errors[FIELD_OF_SLOT[slot]] = problem;
    }
  }
  const hasSlot = (slot: SslSlot) => mode.slots.some((entry) => entry.slot === slot);
  if (hasSlot("cert") && hasSlot("key")) {
    if (ssl.files.cert && !ssl.files.key) errors.sslKey ??= "Add the private key that matches the certificate.";
    if (ssl.files.key && !ssl.files.cert) errors.sslCert ??= "Add the certificate that matches the private key.";
  }
  return errors;
}

/** Slots where a file was chosen earlier but its secret content was not kept. */
export function slotsToReselect(ssl: SslSettings): SslSlot[] {
  return SECRET_SLOTS.filter((slot) => {
    const file = ssl.files[slot];
    return file !== undefined && file.content === "";
  });
}

/** Drops private key material so it is never written to storage. */
export function redactSsl(ssl: SslSettings): SslSettings {
  const files: SslSettings["files"] = {};
  for (const [slot, file] of Object.entries(ssl.files) as [SslSlot, CertFile][]) {
    files[slot] = SECRET_SLOTS.includes(slot) ? { name: file.name, content: "" } : file;
  }
  return { ...ssl, files };
}
