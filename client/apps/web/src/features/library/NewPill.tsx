// "3 new · Show": new artifacts and updates wait behind this button, so rows never move under your
// hand. One for every source shown.
import { useEffect, useState } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { newsIn } from "@cadenza/app-state";
import type { LibraryState, LibraryStore } from "@cadenza/app-state/web";
import { libraryNews } from "@cadenza/strings/libraryNews";
import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "../sources/useSources.ts";

interface Arrival {
  library: LibraryStore;
  row: LibraryItem;
}

const newest = (all: Arrival[]) =>
  all.reduce<Arrival | undefined>((a, b) => (a && a.row.updated_at >= b.row.updated_at ? a : b), undefined);

export function NewPill({ state }: { state: LibraryState }) {
  const { homeLibrary, sources } = useServices();
  const st = useSources();
  // The row to bring into view once the new order is on screen.
  const [target, setTarget] = useState<{ id: string; list: Element }>();
  const home = st.only === null || st.only === "home";
  const others = st.sources.filter((v) => st.only === null || st.only === v.source.id);
  const news = [...(home ? [newsIn(state)] : []), ...others.map((v) => v.waiting)];
  const fresh = news.reduce((n, w) => n + w.fresh, 0);
  const changed = news.reduce((n, w) => n + w.changed, 0);

  useEffect(() => {
    if (!target) return;
    const row = target.list.querySelector<HTMLElement>(`[data-row="${CSS.escape(target.id)}"]`);
    if (!row) return target.list.scrollIntoView?.();
    row.focus({ preventScroll: true });
    row.scrollIntoView?.({ block: "center" });
  }, [target]);

  if (!fresh && !changed) return null;
  const both = fresh > 0 && changed > 0;
  return (
    <button
      type="button"
      className="newpill"
      aria-label={libraryNews.label(fresh, changed)}
      onClick={(e) => {
        const list = e.currentTarget.closest("main, aside");
        const own = home ? homeLibrary.sort() : undefined;
        const found = newest([...(own ? [{ library: homeLibrary, row: own }] : []), ...sources.sortShown()]);
        if (!found || !list) return;
        found.library.bring(found.row.id);
        setTarget({ id: found.row.id, list });
      }}
    >
      <Icon name="up" size={16} />
      <span>
        <span className={both ? "wide-only" : undefined}>{libraryNews.count(fresh, changed)}</span>
        {both && <span className="narrow-only">{libraryNews.changes(fresh + changed)}</span>}
        {libraryNews.show}
      </span>
    </button>
  );
}
