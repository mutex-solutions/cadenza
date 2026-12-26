import { useEffect, useRef, useState } from "react";
import type { LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";

/**
 * Tells a screen reader what starts to need you while the library is open. Rows never move by themselves, so nothing
 * else says it. What a filter or a further page brings is older work, and the open artifact says its own news.
 */
export function NeedsYouNews({ state, currentId }: { state: LibraryState; currentId?: string }) {
  const [said, setSaid] = useState("");
  const last = useRef<{ filters: string; asking: Set<string>; newest: number }>(undefined);
  useEffect(() => {
    if (!state.ready || state.loading) return;
    const { items, waiting, needing } = state.view;
    const rows = [...new Map([...items, ...waiting, ...needing].map((i) => [i.id, i])).values()];
    const asking = rows.filter((i) => i.needs_you);
    const filters = JSON.stringify(state.filters);
    const before = last.current;
    last.current = {
      filters,
      asking: new Set(asking.map((i) => i.id)),
      newest: Math.max(before?.newest ?? 0, ...rows.map((i) => i.updated_at)),
    };
    if (before?.filters !== filters) return;
    const [first, ...more] = asking
      .filter((i) => i.id !== currentId && !before.asking.has(i.id) && i.updated_at > before.newest)
      .sort((a, b) => b.updated_at - a.updated_at);
    if (first) setSaid(S.library.newNeedsYou(first.title, more.length));
  }, [state, currentId]);
  return (
    <p className="sr-only" aria-live="polite">
      {said}
    </p>
  );
}
