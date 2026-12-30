import type { LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";

/** What the "Show 5 more" line at index i belongs to, for a screen reader: "Claude Code shop-web", "Yours". */
export function boxName(rows: readonly LibraryRow[], i: number): string {
  const line = rows[i];
  if (line?.kind === "more" && line.what === "sessions") return S.library.olderSessions;
  for (let n = i - 1; n >= 0; n--) {
    const r = rows[n];
    if (r?.kind === "session") return [r.agent, r.repo].filter(Boolean).join(" ");
    if (r?.kind === "group" || r?.kind === "day") return r.title;
    if (r?.kind === "band") return [r.name, r.hint].filter(Boolean).join(", ");
  }
  return "";
}
