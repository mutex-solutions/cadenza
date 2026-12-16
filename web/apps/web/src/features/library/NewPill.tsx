/**
 * The "1 new artifact" pill on the full-page library (test guide lib-arrive):
 * when artifacts arrive while you are scrolled down, it says how many; a
 * click brings the newest into view (under its machine, so not always at the
 * top). It goes away at the top, on its own after a few seconds, or when clicked.
 */
import { useEffect, useRef, useState } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";

/** Scrolled further than this, arrivals are out of sight (the mock's 120 px). */
const scrolledDown = 120;
const showMs = 5000;

/**
 * The ids in `items` that are newer than everything seen before. Older ids
 * (the next page loading) are not arrivals.
 * @internal Exported for its tests.
 */
export function arrivals(seen: ReadonlySet<string>, newest: number, items: readonly LibraryItem[]): string[] {
  return items.filter((it) => !seen.has(it.id) && it.updated_at > newest).map((it) => it.id);
}

export function NewPill({ items }: { items: readonly LibraryItem[] }) {
  const seen = useRef<{ ids: Set<string>; newest: number } | null>(null);
  const [fresh, setFresh] = useState<string[]>([]);
  const count = fresh.length;

  useEffect(() => {
    const prev = seen.current;
    const newest = items.reduce((m, it) => (it.updated_at > m ? it.updated_at : m), prev?.newest ?? 0);
    if (!prev) {
      if (items.length) seen.current = { ids: new Set(items.map((it) => it.id)), newest };
      return;
    }
    const added = arrivals(prev.ids, prev.newest, items);
    for (const it of items) prev.ids.add(it.id);
    prev.newest = newest;
    if (added.length && window.scrollY > scrolledDown) setFresh((f) => [...added, ...f]);
  }, [items]);

  useEffect(() => {
    if (!count) return;
    const atTop = () => window.scrollY <= scrolledDown && setFresh([]);
    window.addEventListener("scroll", atTop, { passive: true });
    const t = setTimeout(() => setFresh([]), showMs);
    return () => {
      window.removeEventListener("scroll", atTop);
      clearTimeout(t);
    };
  }, [count]);

  if (!count) return null;
  return (
    <button
      type="button"
      className="newpill"
      onClick={() => {
        const row = document.querySelector(`[data-row="${CSS.escape(fresh[0] ?? "")}"]`);
        setFresh([]);
        if (row) row.scrollIntoView({ block: "center" });
        else window.scrollTo({ top: 0 });
      }}
    >
      <Icon name="up" size={16} />
      {S.library.newArtifacts(count)}
    </button>
  );
}
