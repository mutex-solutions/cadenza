import { useEffect, useRef } from "react";
import { emptyText, isFiltered, type LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { foldedPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { DraftRow } from "./DraftRow.tsx";
import { LibraryRow } from "./LibraryRow.tsx";
import { SessionHead } from "./SessionHead.tsx";
import { useDrafts } from "./useDrafts.ts";
import { useListKeys } from "./useListKeys.ts";
import { useMachineName, useSections } from "./useLibrary.ts";

export interface LibraryListProps {
  state: LibraryState;
  compact: boolean;
  /** The artifact open beside the sidebar. */
  currentId?: string;
}

/** Loads the next page when the end of the list scrolls into view. */
function useLoadMore(more: boolean) {
  const { library } = useServices();
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = end.current;
    if (!more || !el || typeof IntersectionObserver !== "function") return;
    const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && void library.loadMore(), { rootMargin: "400px" });
    io.observe(el);
    return () => io.disconnect();
  }, [more, library]);
  return end;
}

/** The groups you folded by clicking their heading (the mock's ## vm0), kept on this device. */
function useFolded(): [Set<string>, (key: string) => void] {
  const raw = foldedPref.use();
  const folded = new Set(raw.split(",").filter(Boolean));
  const toggle = (key: string) => {
    const next = new Set(folded);
    if (!next.delete(key)) next.add(key);
    foldedPref.set([...next].join(","));
  };
  return [folded, toggle];
}

/** The library's headings and rows, for the full page and the sidebar alike. */
export function LibraryList({ state, compact, currentId }: LibraryListProps) {
  const { library } = useServices();
  const { sections, rows } = useSections(state);
  const machineName = useMachineName(state);
  const list = useRef<HTMLDivElement>(null);
  const end = useLoadMore(!!state.next);
  const [folded, toggleFold] = useFolded();
  const tabbable = useListKeys(list, rows, currentId);
  const drafts = useDrafts();
  const now = Date.now();
  const draftRows =
    drafts.length > 0 && !isFiltered(state.filters) ? (
      <ul className="group">
        {drafts.map((d) => (
          <DraftRow key={d.id} draft={d} compact={compact} now={now} />
        ))}
      </ul>
    ) : null;

  if (!state.ready) return <p className="muted lib-msg">{S.app.loading}</p>;
  if (state.error && !state.items.length)
    return (
      <div className="lib-msg">
        <ErrorText error={state.error} />
        <button type="button" className="btn" onClick={() => void library.reload()}>
          {S.library.retry}
        </button>
      </div>
    );
  if (!rows.length && !draftRows)
    return isFiltered(state.filters) ? (
      <div className="lib-empty">
        <b>{emptyText(state.filters, machineName)}</b>
        <span>{S.library.emptyHint}</span>
      </div>
    ) : (
      <p className="lib-empty">{S.library.empty}</p>
    );

  const yours = sections.some((sec) => sec.kind === "yours");

  return (
    <div ref={list} className={`lib-list${compact ? " compact" : ""}`} aria-busy={state.loading}>
      {draftRows && !yours && (
        <section className="lsec" aria-label={S.library.yours}>
          <h2 className="mach">{S.library.yours}</h2>
          {draftRows}
        </section>
      )}
      {sections.map((sec) => (
        <section key={sec.key} className="lsec" aria-label={sec.title || S.library.title}>
          {sec.title && (
            <h2 className={`mach${sec.kind === "starred" ? " star-h" : ""}`}>
              {sec.kind === "starred" ? (
                <>
                  <Icon name="star" size={14} filled />
                  {sec.title}
                </>
              ) : (
                <button type="button" className="fold" aria-expanded={!folded.has(sec.key)} onClick={() => toggleFold(sec.key)}>
                  {sec.title}
                  {sec.note && <span className="note">{sec.note}</span>}
                </button>
              )}
            </h2>
          )}
          {!folded.has(sec.key) && sec.kind === "yours" && draftRows}
          {!folded.has(sec.key) &&
            sec.blocks.map((b) => (
              <div key={b.key} className="sess">
                {b.head && <SessionHead head={b.head} now={now} />}
                <ul className="group">
                  {b.items.map((it) => (
                    <LibraryRow
                      key={it.id}
                      item={it}
                      agentInHeading={!!b.head}
                      compact={compact}
                      current={it.id === currentId}
                      tabbable={it.id === tabbable}
                      now={now}
                    />
                  ))}
                </ul>
              </div>
            ))}
        </section>
      ))}
      {state.next && (
        <div ref={end} className="lib-more">
          <button type="button" className="btn" disabled={state.loadingMore} onClick={() => void library.loadMore()}>
            {state.loadingMore ? S.library.loadingMore : S.library.loadMore}
          </button>
        </div>
      )}
    </div>
  );
}
