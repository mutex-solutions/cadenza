import { useEffect, useRef, useState } from "react";
import { needsYouNews, type LibraryState } from "@cadenza/app-state/web";

/**
 * Tells a screen reader what starts to need you while the library is open. Rows never move by themselves, so nothing
 * else says it. What a filter or a further page brings is older work, and the open artifact says its own news.
 */
export function NeedsYouNews({ state, currentId }: { state: LibraryState; currentId?: string }) {
  const [said, setSaid] = useState({ text: "", nth: 0 });
  /** The rows of the last answer, and whether each needed you. */
  const last = useRef<{ filters: string; asked: Map<string, boolean>; newest: number }>(undefined);
  useEffect(() => {
    // After a failed load nothing is known: what the next answer brings was there before.
    if (!state.ready || state.loading || state.error) return;
    const { items, waiting, needing } = state.view;
    const rows = [...new Map([...items, ...waiting, ...needing].map((i) => [i.id, i])).values()];
    const filters = JSON.stringify(state.filters);
    const before = last.current;
    last.current = {
      filters,
      asked: new Map(rows.map((i) => [i.id, !!i.needs_you])),
      newest: Math.max(before?.newest ?? 0, ...rows.map((i) => i.updated_at)),
    };
    if (before?.filters !== filters) return;
    // An agent's request for access doesn't change a row's time, so the time counts only for a row not seen before.
    const started = (i: (typeof rows)[number]) => (before.asked.has(i.id) ? !before.asked.get(i.id) : i.updated_at > before.newest);
    const text = needsYouNews(rows.filter((i) => i.needs_you && i.id !== currentId && started(i)));
    if (text) setSaid(({ nth }) => ({ text, nth: nth + 1 }));
  }, [state, currentId]);
  return (
    <p className="sr-only" aria-live="polite">
      {/* A new one each time, so the same words are said again. */}
      <span key={said.nth}>{said.text}</span>
    </p>
  );
}
