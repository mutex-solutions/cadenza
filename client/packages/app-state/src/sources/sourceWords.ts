// Names for display, apart from the rules for adding and changing servers.
import type { Source } from "./sources.ts";

export type NamedSource = Pick<Source, "id" | "name"> & { url?: string; host?: string };

/** What to say where a source has just one line of text. */
export function sourceWords(list: readonly NamedSource[] | undefined, s: NamedSource): string {
  const hint = sourceHint(list ?? [], s);
  return hint ? `${s.name} (${hint})` : s.name;
}

/**
 * What tells a source apart where you choose one: its address (host and port) when another source has the same
 * name, as two servers on one computer do; otherwise nothing.
 */
export function sourceHint(list: readonly { id: string; name: string }[], s: NamedSource): string | undefined {
  if (!list.some((o) => o.id !== s.id && o.name === s.name)) return undefined;
  if (!s.url) {
    const host = s.host ?? s.id;
    return /[/?#@]/.test(host) ? undefined : host;
  }
  try {
    return new URL(s.url).host;
  } catch {
    return undefined;
  }
}
