/** The parts of the library that load just after its rows show (bundle budget). */
import { useState, type ComponentType, type ReactNode } from "react";
import { GROUP_OPTIONS } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { StartIcon } from "@cadenza/ui-web";
import { useFirstScreen } from "../../app/firstScreen.ts";
import { lazy, LoadingBoundary } from "../../app/lazy.ts";
import { byItself } from "../../app/staleChunks.ts";

import { KeysRoom } from "../keys/room.tsx";

type Late = typeof import("./late.ts");
let late: Late | undefined;

/** @internal Exported for the tests. */
export async function loadLate(): Promise<Late> {
  late = await import("./late.ts");
  return late;
}

/**
 * A part from there; `meanwhile` holds its place until it has loaded. One that shows only when it is needed loads then;
 * the others wait for the rows. `opened`: the person opened it, and a message says when it can't come.
 */
function part<P extends object>(
  pick: (m: Late) => ComponentType<P>,
  { needed = false, opened = false, meanwhile }: { needed?: boolean; opened?: boolean; meanwhile?: (p: P) => ReactNode } = {},
): ComponentType<P> {
  const Loading = lazy(
    () => loadLate().then((m) => ({ default: pick(m) })),
    opened ? undefined : byItself(false, true),
  ) as unknown as ComponentType<P>;
  return function LatePart(props: P) {
    // One or the other for as long as it is on screen: changing it would close an open menu.
    const [Part] = useState(() => (late ? pick(late) : Loading));
    const loads = useFirstScreen() || needed || Part !== Loading;
    // Only this part's own file has the stand-in: what a part that is here asks for later has a place of its own.
    const waiting = Part === Loading ? meanwhile?.(props) : null;
    return <LoadingBoundary fallback={waiting}>{loads ? <Part {...props} /> : meanwhile?.(props)}</LoadingBoundary>;
  };
}

export const FilterMenu = part((m) => m.FilterMenu, {
  meanwhile: (p) => (
    <button type="button" className="chip fbtn" aria-label={S.library.filter} disabled>
      <StartIcon name="funnel" size={14} />
      {!p.compact && <span>{S.library.filter}</span>}
      {!p.compact && <StartIcon name="down" size={12} />}
    </button>
  ),
});
export const GroupByMenu = part((m) => m.GroupByMenu, {
  meanwhile: (p) => (
    <button type="button" className="grp-btn" aria-label={S.library.groupBy} disabled>
      <StartIcon name="lines" />
      {!p.compact && <span>{GROUP_OPTIONS.find((g) => g.id === p.groupBy)?.label}</span>}
    </button>
  ),
});
export const ClosedNoteRows = part((m) => m.ClosedNoteRows);
export const DraftRow = part((m) => m.DraftRow, { needed: true });
export const LibraryEmpty = part((m) => m.LibraryEmpty, { needed: true, opened: true });
/** The keys agents use now, where the server offers that. */
export const LibraryKeys = part((m) => m.LibraryKeys, { meanwhile: () => <KeysRoom /> });
/** What changes after the rows show; what is there before is no news. */
export const NeedsYouNews = part((m) => m.NeedsYouNews);
export const NewPill = part((m) => m.NewPill);
export const Older = part((m) => m.Older, {
  needed: true,
  meanwhile: (p) => (
    <div className="older older-h">
      {S.library.olderSessions} · {p.older.count}
    </div>
  ),
});
export const RecentList = part((m) => m.RecentList, { needed: true, opened: true });
export const ResultWords = part((m) => m.ResultWords, { needed: true });
export const RowMenu = part((m) => m.RowMenu);
