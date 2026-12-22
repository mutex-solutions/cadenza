/**
 * The "1 new artifact" pill on the full-page library while you are scrolled down; a click brings the newest into
 * view (under its machine, so not always at the top). It stays until you scroll back up or click it.
 */
import { useEffect, useRef, useState } from "react";
import { arrivals } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";

/** Scrolled further than this (px), arrivals are out of sight. */
const scrolledDown = 120;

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
    return () => window.removeEventListener("scroll", atTop);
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
