// "3 new · Show": new artifacts wait behind this button, so rows never move under your hand. One for every source shown.
import { useEffect, useState } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import type { LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "../sources/useSources.ts";

const newest = (rows: LibraryItem[]) =>
  rows.reduce<LibraryItem | undefined>((a, b) => (a && a.updated_at >= b.updated_at ? a : b), undefined);

export function NewPill({ state }: { state: LibraryState }) {
  const { homeLibrary, sources } = useServices();
  const st = useSources();
  // The row to bring into view once the new order is on screen.
  const [target, setTarget] = useState<{ id: string; list: Element }>();
  const home = st.only === null || st.only === "home";
  const others = st.sources.filter((v) => st.only === null || st.only === v.source.id);
  const count = others.reduce((n, v) => n + v.waiting, home ? state.view.waiting.length : 0);

  useEffect(() => {
    if (!target) return;
    // Under a group folded by hand it has no row on screen: then the top of the list.
    const row = target.list.querySelector<HTMLElement>(`[data-row="${CSS.escape(target.id)}"]`);
    if (!row) return target.list.scrollIntoView?.();
    row.focus({ preventScroll: true });
    row.scrollIntoView?.({ block: "center" });
  }, [target]);

  if (!count) return null;
  return (
    <button
      type="button"
      className="newpill"
      aria-label={S.library.newShowLabel(count)}
      onClick={(e) => {
        const list = e.currentTarget.closest("main, aside");
        const own = home ? homeLibrary.sort() : undefined;
        const row = newest([...(own ? [own] : []), ...sources.sortShown()]);
        if (row && list) setTarget({ id: row.id, list });
      }}
    >
      <Icon name="up" size={16} />
      {S.library.newShow(count)}
    </button>
  );
}
