const LOGO_TYPES = ["image/png", "image/jpeg", "image/webp"] as const;
const LOGO_MAX_BYTES = 256 * 1024;

/** Returns an error message, or null when the file can be used as a project logo. */
export function validateLogoFile(type: string, size: number): string | null {
  if (!(LOGO_TYPES as readonly string[]).includes(type)) return "Use a PNG, JPG, or WebP image.";
  if (size > LOGO_MAX_BYTES) return "The image must be 256 KB or smaller.";
  return null;
}
