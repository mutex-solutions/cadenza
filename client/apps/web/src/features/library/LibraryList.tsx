import { useCallback, useEffect, useRef, type ReactNode } from "react";
import { agoText, dayKey, endsRecent, isFiltered, repoName, type GroupBy, type SessionBlock } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { rowsShown } from "../../app/rowsShown.ts";
import { useServices } from "../../app/services.tsx";
import { useStill } from "../../app/still.ts";
import { AwayLine } from "./AwayLine.tsx";
import { Block, GroupHead } from "./LibraryGroups.tsx";
import { ClosedNoteRows, DraftRow, LibraryEmpty, Older } from "./lazy.tsx";
import { LibraryRow } from "./LibraryRow.tsx";
import { useDrafts } from "./useDrafts.ts";
import { useEndInView } from "./useEndInView.ts";
import { useFolded } from "./useFolded.ts";
import { useRowGroups } from "./useRowGroups.tsx";
import { useListKeys } from "./useListKeys.ts";
import { useSections } from "./useLibrary.ts";
import { machineState, useMachineStates } from "./useMachineStates.ts";

export interface LibraryListProps {
  state: LibraryState;
  compact: boolean;
  /** The artifact open beside the sidebar. */
  currentId?: string;
  /** You folded the whole source: only the rows that always show. */
  shut?: boolean;
  /** It stands under its source's band, which says itself that the source is away. */
  banded?: boolean;
}

/**
 * Loads the next page when the end of the list comes near. A page can end up in folded sessions and leave the end where
 * it is: then it looks again after each page, as long as recent work can follow. Older work waits for you.
 */
function useLoadMore(state: LibraryState, shut: boolean) {
  const { library } = useServices();
  const end = useRef<HTMLDivElement>(null);
  const { next, loading, view } = state;
  const more = !shut && next && (endsRecent(view, Date.now()) ? `${next} ${loading}` : "older");
  useEffect(() => {
    const el = end.current;
    if (!more || !el || typeof IntersectionObserver !== "function") return;
    const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && void library.loadMore(), { rootMargin: "400px" });
    io.observe(el);
    return () => io.disconnect();
  }, [more, library]);
  const done = !next;
  return useCallback(
    (el: HTMLDivElement | null) => {
      end.current = el;
      if (!el) return;
      if (done) hideMore(el);
      else el.classList.remove("gone");
    },
    [done],
  );
}

/** Keep the following band under the pointer. Hold the page height until the band is back in place: otherwise
 * the browser clamps the scroll when the footer goes, and a click can miss even at the very end of the page. */
function hideMore(el: HTMLElement) {
  const main = el.closest<HTMLElement>(".lib-main");
  const band = el.closest(".src-sec")?.nextElementSibling;
  if (main && band?.matches(".src-sec") && scrollY + innerHeight + el.offsetHeight > document.documentElement.scrollHeight) {
    const top = band.getBoundingClientRect().top;
    if (top < innerHeight) {
      const min = main.style.minHeight;
      main.style.minHeight = `${main.getBoundingClientRect().height}px`;
      el.classList.add("gone");
      window.scrollBy({ top: Math.round(band.getBoundingClientRect().top - top), behavior: "instant" });
      main.style.minHeight = min;
      return;
    }
  }
  el.classList.add("gone");
}

/**
 * What stands under the list while more can follow. When nothing does, it stays unseen as it was: its room keeps the rows
 * of a list scrolled to its end where they are. An answer to other filters is another list, without that room.
 */
function useKept(more: ReactNode, list: unknown): ReactNode {
  const last = useRef({ more, list });
  if (more || last.current.list !== list) last.current = { more, list };
  return last.current.more;
}

/** Opens the list as far as the open artifact: once for each artifact and order, so you can still fold what is around it. */
function useReveal(state: LibraryState, id: string | undefined) {
  const { library } = useServices();
  const { turn } = state.view;
  const here = state.items.some((i) => i.id === id);
  const settled = !id || here || (state.ready && !state.error);
  useEffect(() => {
    if (settled) library.reveal(id);
  }, [library, id, here, settled, turn]);
}

/** The group a draft sits in: its day, or the phone or browser it was started on when grouping by client, else Yours. */
function draftGroup(d: DraftSummary, by: GroupBy, now: number): string {
  if (by === "date") return dayKey(d.updated_at, now);
  return by === "client" && d.client_name ? `c:${d.client_name}` : "yours";
}

/** The library's headings and rows, for the full page and the sidebar alike. */
export function LibraryList({ state: latest, compact, currentId, shut: allShut = false, banded }: LibraryListProps) {
  const { library, source } = useServices();
  // A search flattens the groups. Keep the pressed row under its original parent through the click.
  const state = useStill(latest);
  const now = Date.now();
  const byDate = state.groupBy === "date";
  // A search finds them too; another filter is about what an artifact is.
  const drafts = useDrafts(!isFiltered({ ...state.filters, q: "" }) && !allShut, state.filters.q.trim());
  const draftKeys = [...new Set(drafts.map((d) => draftGroup(d, state.groupBy, now)))];
  const { sections, rows, limited, always } = useSections(state, draftKeys.join("\n"), currentId);
  const empty = !rows.length && !drafts.length && !sections.some((sec) => sec.older);
  const prompt = empty && state.ready && !state.error && !isFiltered(state.filters);
  const headings = !state.filters.q.trim() && !byDate;
  const seen = useMachineStates(!allShut && (headings || prompt));
  const list = useRef<HTMLDivElement>(null);
  const end = useLoadMore(state, allShut);
  const { folded, toggle: toggleFold } = useFolded(source?.id);
  const tabbable = useListKeys(list, rows, currentId);
  useReveal(state, currentId);
  useEffect(() => {
    if (!compact) rowsShown(library, rows);
  }, [compact, library, rows]);
  const loaded = state.counts && state.view.pages.at(-1);
  const more = useKept(
    state.next && (
      <>
        <button type="button" className="btn" disabled={state.loadingMore} onClick={() => void library.loadMore()}>
          {state.loadingMore ? S.library.loadingMore : S.library.loadMore}
        </button>
        {/* What a page brings can go into folded lines further up: this says that it came. */}
        {limited && loaded && (
          <p className="muted" role="status">
            {S.library.loadedSoFar(state.view.pages.length, state.counts?.total ?? 0, agoText(loaded.updated_at, now))}
          </p>
        )}
      </>
    ),
    state.answered,
  );
  useEndInView(list, !!state.next, !!state.error);
  const fold = (key: string) => {
    library.bring();
    toggleFold(key);
  };
  const { group, links } = useRowGroups(currentId, (it, said) => (
    <LibraryRow
      item={it}
      compact={compact}
      current={it.id === currentId}
      tabbable={it.id === tabbable}
      now={now}
      done={state.view.done.includes(it.id)}
      said={said}
    />
  ));
  const draftList = (list: DraftSummary[]) =>
    list.length > 0 ? (
      <ul className="group">
        {list.map((d) => (
          <DraftRow key={d.id} draft={d} compact={compact} now={now} />
        ))}
      </ul>
    ) : null;
  const draftsIn = (key: string) => draftList(drafts.filter((d) => draftGroup(d, state.groupBy, now) === key));
  // One flat list has no headings: its drafts sit under their own Yours.
  const draftRows = sections.some((sec) => draftKeys.includes(sec.key)) ? null : draftList(drafts);

  const block = (b: SessionBlock, where: string) => (
    <Block key={b.key} block={b} where={where} currentId={currentId} now={now}>
      {group([...b.items, ...(b.pins ?? [])], `${where}\n${(b.head?.repo && repoName(b.head.repo)) ?? ""}`)}
    </Block>
  );

  const show = (content: ReactNode) => (
    <div ref={list} className={`lib-list${compact ? " compact" : ""}`} aria-busy={state.loading} data-keylist>
      {content}
      {links}
    </div>
  );
  if (allShut) return always.length ? show(group(always)) : null;
  if (!state.ready) return <p className="muted lib-msg">{S.app.loading}</p>;
  if (state.error && !state.items.length && !drafts.length)
    return (
      <>
        <ClosedNoteRows now={now} />
        <div className="lib-msg">
          <ErrorText error={state.error} />
          <button type="button" className="btn" onClick={() => void library.reload()}>
            {S.library.retry}
          </button>
        </div>
      </>
    );
  if (empty) return <LibraryEmpty state={state} paired={seen.size > 0} />;

  return show(
    <>
      {!isFiltered(state.filters) && <ClosedNoteRows now={now} />}
      {draftRows && (
        <section className="lsec" aria-label={S.library.yours}>
          <h2 className="mach">{S.library.yours}</h2>
          {draftRows}
        </section>
      )}
      {/* Every row under Needs you is answered, and no new one waits: they stay, as Done. */}
      {state.filters.need && state.view.done.length > 0 && state.view.done.length === state.items.length && !state.view.waiting.length && (
        <p className="lib-zero" role="status">
          {S.library.nothingNeedsYou}
        </p>
      )}
      {sections.map((sec) => {
        const folds = limited && !byDate;
        const shut = folds && folded(sec.key);
        return (
          <section key={sec.key} className="lsec" aria-label={sec.title || S.library.title}>
            {sec.title && (
              <GroupHead
                section={sec}
                compact={compact}
                byDate={byDate}
                machine={sec.kind.startsWith("m:") && seen.size > 0 ? machineState(seen.get(sec.kind.slice(2))) : undefined}
                fold={folds ? { shut, toggle: () => fold(sec.key) } : undefined}
              />
            )}
            {shut && group(sec.pins ?? [], sec.title)}
            {!shut && draftsIn(sec.key)}
            {!shut && sec.blocks.map((b) => block(b, sec.title))}
            {!shut && sec.older && (
              <Older older={sec.older} where={sec.title} currentId={currentId} pins={group(sec.older.pins, sec.title)}>
                {sec.older.open && sec.older.blocks.map((b) => block(b, sec.title))}
              </Older>
            )}
          </section>
        );
      })}
      {more && (
        <div ref={end} className="lib-more">
          {more}
        </div>
      )}
      {!banded && <AwayLine away={!!state.error} onRetry={() => void library.reload()} />}
    </>,
  );
}
