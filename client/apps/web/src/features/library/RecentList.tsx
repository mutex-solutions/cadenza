import { useRef, useSyncExternalStore, type MouseEvent } from "react";
import {
  recentItem,
  recentLabel,
  recentLine,
  recentMatching,
  recentSource,
  recentTitle,
  recentWhen,
  rowNewLabel,
  rowWhat,
  type RecentEntry,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon, type IconName } from "@cadenza/ui-web";
import { artifactPath, navigate } from "../../app/router.tsx";
import { useRowKeys } from "../../app/rowKeys.ts";
import { useServices } from "../../app/services.tsx";
import { sourceNames } from "../sources/sourceNames.ts";
import { useSources } from "../sources/useSources.ts";
import { useRecent } from "./useRecent.ts";

const KIND_ICON: Record<RecentEntry["kind"], IconName> = { artifact: "lines", public: "globe", shared: "people" };

/** Where an entry opens: an artifact here or on another source, or the link itself. */
function hrefOf(e: RecentEntry): string {
  if (e.kind !== "artifact" || !e.id) return e.url;
  return e.source ? `/sources/${encodeURIComponent(e.source)}${artifactPath(e.id)}` : artifactPath(e.id);
}

/** Recently viewed: what this browser opened, newest first; each can be removed, or all at once, with Undo. */
export function RecentList({ compact, q }: { compact: boolean; q: string }) {
  const { recent, homeLibrary, toaster } = useServices();
  const { list: places } = sourceNames(useSources());
  const { entries } = useRecent();
  const items = useSyncExternalStore(homeLibrary.subscribe, homeLibrary.getState).items;
  const shown = recentMatching(entries, q);
  const now = Date.now();
  const list = useRef<HTMLElement>(null);
  useRowKeys(list, "a.row", { pages: 10 });
  const undoable = (text: string, change: () => void) => {
    const before = recent.getState().entries;
    change();
    toaster.show(text, () => recent.restore(before));
  };
  const open = (e: RecentEntry, ev: MouseEvent<HTMLAnchorElement>) => {
    if (ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
    if (e.kind === "artifact") {
      ev.preventDefault();
      navigate(hrefOf(e));
    } else recent.opened(e);
  };
  return (
    <section ref={list} className={`lib-list recent${compact ? " compact" : ""}`} aria-label={S.library.recent} data-keylist>
      <div className="recent-h">
        <h2 className="mach">{S.library.recent}</h2>
        {entries.length > 0 && (
          <button type="button" className="linkbtn" onClick={() => undoable(S.libraryLater.recentCleared, () => recent.clear())}>
            {S.libraryLater.recentClearAll}
          </button>
        )}
      </div>
      {shown.length === 0 ? (
        <div className="lib-empty">
          <b>{q.trim() ? S.libraryLater.recentNoMatch(q.trim()) : S.libraryLater.recentEmpty}.</b>
          {!q.trim() && <span>{S.libraryLater.recentEmptyHint}</span>}
        </div>
      ) : (
        <ul className="group">
          {shown.map((e) => {
            const item = e.source ? undefined : recentItem(e, items);
            const newLabel = item ? rowNewLabel(item, entries, e.source ?? "") : "";
            // An artifact's kind line comes from its row when the library has it.
            const entry = recentSource(e, places);
            const shown = item && e.kind === "artifact" ? { ...entry, what: rowWhat(item) } : entry;
            return (
              <li key={e.url} className="lrow">
                <a href={hrefOf(e)} className="row" aria-label={recentLabel(shown, now, newLabel)} onClick={(ev) => open(e, ev)}>
                  <span className="rk" aria-hidden="true">
                    <Icon name={KIND_ICON[e.kind]} size={16} />
                  </span>
                  <span className="rtx">
                    <span className="ttl">
                      {newLabel && <i className="new-dot" title={newLabel} />}
                      {recentTitle(e)}
                    </span>
                    {(!compact || entry !== e) && (
                      <span className={entry === e ? "what" : "what recent-source"}>{compact ? entry.where : recentLine(shown)}</span>
                    )}
                    <span className="meta" aria-hidden="true">
                      <span className="when">{recentWhen(e, now)}</span>
                    </span>
                  </span>
                </a>
                <button
                  type="button"
                  className="ibtn row-x"
                  aria-label={S.libraryLater.recentRemove(entry === e ? recentTitle(e) : `${recentTitle(e)}, ${entry.where}`)}
                  onClick={() => undoable(S.libraryLater.recentRemoved, () => recent.remove(e.url))}
                >
                  <Icon name="close" size={14} />
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
