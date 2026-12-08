export const IMAGE_ACCEPT = "image/png,image/jpeg,image/webp,image/gif,image/svg+xml,image/avif";
export const MAX_PHOTO_BYTES = 15 * 1024 * 1024;
const IMAGE_EXT_RE = /\.(png|jpe?g|webp|gif|svg|avif)$/i;

/** Checks whether a selected/dropped file is a supported image format. */
export function isSupportedImageFile(file: Pick<File, "type" | "name">): boolean {
  if (file.type && file.type.toLowerCase().startsWith("image/")) return true;
  return IMAGE_EXT_RE.test(file.name);
}
