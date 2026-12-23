import { useEffect, useRef } from "react";
import { emptyText, isFiltered, type GroupBy, type LibraryState } from "@cadenza/app-state";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { DraftRow } from "./DraftRow.tsx";
import { LibraryRow } from "./LibraryRow.tsx";
import { SessionHead } from "./SessionHead.tsx";
import { useDrafts } from "./useDrafts.ts";
import { useFolded } from "./useFolded.ts";
import { useListKeys } from "./useListKeys.ts";
import { useMachineName, useSections } from "./useLibrary.ts";
import { machineState, useMachineStates } from "./useMachineStates.ts";

/** A first prompt that shows the whole loop: the agent asks, you answer here, it reads your answer. */
const TRY_PROMPT =
  "Ask me in Cadenza whether to use the dark theme for tomorrow's demo. We need to choose before taking screenshots. " +
  "If yes, use Dark; if no, keep Light. Wait and tell me my answer.";

export interface LibraryListProps {
  state: LibraryState;
  compact: boolean;
  /** The artifact open beside the sidebar. */
  currentId?: string;
}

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

/** The group a draft sits in: the phone or browser it was started on when grouping by client, else Yours. */
function draftGroup(d: DraftSummary, by: GroupBy): string {
  return by === "client" && d.client_name ? `c:${d.client_name}` : "yours";
}

/** The library's headings and rows, for the full page and the sidebar alike. */
export function LibraryList({ state, compact, currentId }: LibraryListProps) {
  const { library, source } = useServices();
  const seen = useMachineStates();
  const allDrafts = useDrafts();
  const drafts = isFiltered(state.filters) ? [] : allDrafts;
  const draftKeys = [...new Set(drafts.map((d) => draftGroup(d, state.groupBy)))];
  const { sections, rows } = useSections(state, draftKeys.join("\n"));
  const machineName = useMachineName(state);
  const list = useRef<HTMLDivElement>(null);
  const end = useLoadMore(!!state.next);
  const { folded, toggle: toggleFold } = useFolded(source?.id);
  const tabbable = useListKeys(list, rows, currentId);
  const now = Date.now();
  const draftList = (list: DraftSummary[]) =>
    list.length > 0 ? (
      <ul className="group">
        {list.map((d) => (
          <DraftRow key={d.id} draft={d} compact={compact} now={now} />
        ))}
      </ul>
    ) : null;
  const draftsIn = (key: string) => draftList(drafts.filter((d) => draftGroup(d, state.groupBy) === key));
  // One flat list has no headings: its drafts sit under their own Yours.
  const draftRows = sections.some((sec) => draftKeys.includes(sec.key)) ? null : draftList(drafts);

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
  if (!rows.length && !drafts.length) {
    const f = state.filters;
    if (!isFiltered(f))
      return seen.size > 0 ? (
        <div className="lib-empty">
          <b>Your CLI is paired.</b>
          <span>
            Run <span className="mono">cadenza setup</span> on that computer if you haven't, start a new agent session and try:
          </span>
          <span className="mono lib-try">{TRY_PROMPT}</span>
        </div>
      ) : (
        <div className="lib-empty">
          <b>Nothing here yet.</b>
          <span>
            Add a canvas or upload files with +. Or <Link to="/settings/clients?pair">pair a CLI</Link>: its agents add artifacts with{" "}
            <span className="mono">cadenza post</span>.
          </span>
        </div>
      );
    const hint = f.q.trim()
      ? S.library.searchLooksAt
      : f.need
        ? "Questions, approvals and access requests show up here."
        : f.who === "yours"
          ? "Add a canvas or upload files with +."
          : S.library.emptyHint;
    return (
      <div className="lib-empty">
        <b>{emptyText(f, machineName)}.</b>
        <span>{hint}</span>
        {f.q.trim() && (
          <button type="button" className="linkbtn" onClick={() => library.setFilters((x) => ({ ...x, q: "" }))}>
            {S.library.clearSearch}
          </button>
        )}
      </div>
    );
  }

  return (
    <div ref={list} className={`lib-list${compact ? " compact" : ""}`} aria-busy={state.loading} data-keylist>
      {state.error && (
        <p className="lib-offline" role="status">
          Can't reach the server. Showing what was loaded before.{" "}
          <button type="button" className="linkbtn" onClick={() => void library.reload()}>
            {S.library.retry}
          </button>
        </p>
      )}
      {draftRows && (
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
                <button type="button" className="fold" aria-expanded={!folded(sec.key)} onClick={() => toggleFold(sec.key)}>
                  {sec.kind.startsWith("m:") && seen.size > 0 && (
                    <i className={`mdot${machineState(seen.get(sec.kind.slice(2))).online ? " on" : ""}`} aria-hidden="true" />
                  )}
                  <span className="fold-title">{sec.title}</span>
                  {sec.kind.startsWith("m:") && seen.size > 0 && (
                    <span className={`note mstate${machineState(seen.get(sec.kind.slice(2))).online ? " on" : ""}`}>
                      {compact
                        ? machineState(seen.get(sec.kind.slice(2))).online
                          ? "online"
                          : "offline"
                        : machineState(seen.get(sec.kind.slice(2))).text}
                    </span>
                  )}
                  {sec.note && <span className="note">{sec.note}</span>}
                </button>
              )}
            </h2>
          )}
          {!folded(sec.key) && draftsIn(sec.key)}
          {!folded(sec.key) &&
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
