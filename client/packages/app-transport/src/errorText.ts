// How both apps word an error: the server's lower-case phrases ("that code isn't right: 4 tries left") as sentences.

/**
 * A phrase as a sentence; one that starts with an id, a name, a code or an address ("t_123 not found",
 * "ana@example.com already has a copy") keeps its first word.
 * @internal Exported for its tests.
 */
export function sentence(phrase: string): string {
  let s = phrase.trim();
  if (!s) return s;
  if (/^[a-z][a-z']*(?![\w-]|[@.]\w)/.test(s)) s = s.charAt(0).toUpperCase() + s.slice(1);
  return /[.!?…]$/.test(s) ? s : `${s}.`;
}

/** The message and fix of any error, each a sentence, as the apps show them. */
export function errorParts(err: unknown): { message: string; fix?: string } {
  if (err && typeof err === "object" && "message" in err) {
    const e = err as { message: unknown; fix?: unknown };
    const message = sentence(String(e.message));
    const fix = typeof e.fix === "string" && e.fix.trim() ? sentence(e.fix) : undefined;
    return fix ? { message, fix } : { message };
  }
  return { message: sentence(String(err)) };
}

/** An error as one line: its message, then its fix. */
export function errorLine(err: unknown): string {
  const { message, fix } = errorParts(err);
  return fix ? `${message} ${fix}` : message;
}
