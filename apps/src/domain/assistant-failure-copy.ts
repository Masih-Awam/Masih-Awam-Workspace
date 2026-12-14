/**
 * Plain-language wording for assistant turns that end without applying anything. Nexus keeps its own technical messages for
 * logs and traces; the person using the chat sees what happened to their project and what they can do next.
 */

const COPY: Readonly<Record<string, string>> = {
  no_model_block_in_output:
    "The assistant replied with an explanation instead of changes, so nothing was applied and your project is unchanged. Retry, or use Resume Build to continue from the last saved step.",
  no_model_changes:
    "The assistant found nothing to change, so nothing was applied. If errors or warnings remain, run the fix again.",
  provider_empty_output:
    "The AI provider returned an empty answer, so nothing was applied and your project is unchanged. Retry in a moment.",
};

/** Technical messages from before a code was attached to the failure (a build blocker, a saved turn). */
const LEGACY_MESSAGES: ReadonlyArray<readonly [string, string]> = [
  ["Model output contained no <model> block", "no_model_block_in_output"],
  ["Model returned an empty <model> block", "no_model_changes"],
  ["Provider returned empty output", "provider_empty_output"],
];

/** The friendly wording for a failure code, or for a known technical message when no code is available; null when there is none. */
export function friendlyFailureCopy(code: string | null | undefined, message?: string | null): string | null {
  if (code && COPY[code]) return COPY[code] ?? null;
  const text = message?.trim() ?? "";
  const legacy = LEGACY_MESSAGES.find(([prefix]) => text.startsWith(prefix));
  return legacy ? (COPY[legacy[1]] ?? null) : null;
}
