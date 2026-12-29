import { serverNow } from "@cadenza/app-transport";
import { HOME, drawingWaits, onUnsaved } from "../../app/unsentWords.ts";
import { memo, Suspense, useEffect, useState, useSyncExternalStore, type MouseEvent } from "react";
import { foundVersion, rowFacts, rowNewLabel, rowThumb, shortAgo, type RowItem } from "@cadenza/app-state";
import { StartIcon } from "@cadenza/ui-web";
import { foundPath, Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useCopyPage } from "../../app/useCopyPage.ts";
import { lazy } from "../../app/lazy.ts";
import { byItself } from "../../app/staleChunks.ts";
import { RowMenu } from "./lazy.tsx";
import { openRowMenu } from "./rowEl.ts";
import { FactLines, TitleLine } from "./RowText.tsx";

// Only Archived shows it, so it loads there.
const ArchivedBy = lazy(() => import("./ArchivedBy.tsx"), byItself());

export interface LibraryRowProps {
  item: RowItem;
  /** The sidebar's rows: no thumbnail, and the short words. */
  compact: boolean;
  /** The artifact open beside the sidebar. */
  current: boolean;
  /** The row that takes Tab (the library is one Tab stop; arrows move inside). */
  tabbable: boolean;
  now: number;
  /** Answered under Needs you: it keeps its place until the order is made new. */
  done?: boolean;
  /** What the headings above it say already (rowFacts). */
  said?: string;
}

/** The second click of a double click on "Show 5 more" lands on the row that came under the pointer: it opens nothing. */
function onlyFirst(e: MouseEvent): boolean {
  if (e.detail > 1) e.preventDefault();
  return e.detail <= 1;
}

function Thumb({ item }: { item: RowItem }) {
  // A picture's link runs out: then the row shows the file's type instead of a broken image.
  const [failed, setFailed] = useState<string>();
  const t = rowThumb(item, failed);
  if (t.kind === "image")
    return (
      <span className={item.kind === "drawing" ? "thumb drawing" : "thumb"} aria-hidden="true">
        <img src={t.url} alt="" loading="lazy" onError={() => setFailed(t.url)} />
      </span>
    );
  if (t.kind === "ext" && item.kind !== "drawing")
    return (
      <span className="thumb ext" aria-hidden="true">
        <b>{t.label}</b>
      </span>
    );
  if (t.kind === "bars")
    return (
      <span className="thumb" aria-hidden="true">
        <span className="bars">
          <b style={{ height: "92%" }} />
          <b style={{ height: "64%" }} />
          <b className="hi" style={{ height: "40%" }} />
          <b className="hi" style={{ height: "24%" }} />
        </span>
      </span>
    );
  return (
    <span className="thumb" aria-hidden="true">
      <span className="tx">
        <i className="d" style={{ width: "62%" }} />
        <i />
        <i style={{ width: "84%" }} />
        {t.kind === "canvas" ? <b className="timg" /> : <i style={{ width: "70%" }} />}
      </span>
    </span>
  );
}

// A focus move or another page is not a change to every row. The clock matters only when a label changes.
function sameRow(a: LibraryRowProps, b: LibraryRowProps): boolean {
  const { item } = a;
  const sameTime = (at?: number) => at === undefined || shortAgo(at, a.now) === shortAgo(at, b.now);
  return (
    item === b.item &&
    a.compact === b.compact &&
    a.current === b.current &&
    a.tabbable === b.tabbable &&
    a.done === b.done &&
    a.said === b.said &&
    (a.now === b.now || (sameTime(item.updated_at) && sameTime(item.archived_by?.at)))
  );
}

const LONGEST_TIMER = 2 ** 31 - 1;

/** The time a row is drawn for: once more at the moment its last open page ends. */
function useRowTime(item: RowItem, now: number): number {
  const [ended, end] = useState(0);
  const until = item.public_until ?? 0;
  useEffect(() => {
    const left = until - serverNow();
    if (left <= 0 || left > LONGEST_TIMER) return;
    const timer = setTimeout(() => end(Date.now()), left);
    return () => clearTimeout(timer);
  }, [until]);
  return Math.max(now, ended);
}

/** One artifact: title and time, from whom, what it is, who can see it, what waits, and a thumbnail. */
function ArtifactRow({ item, compact, current, tabbable, now: drawn, done = false, said }: LibraryRowProps) {
  const now = useRowTime(item, drawn);
  // Another server can say anything here: only the page of a copy is a link, and there is nothing else to open.
  const sharedURL = item.author === "shared" ? item.shared_url : undefined;
  const shared = useCopyPage(sharedURL, item.title);
  const { recent, source } = useServices();
  const unsaved = useSyncExternalStore(
    onUnsaved,
    () => (item.kind === "drawing" || item.kind === "canvas") && drawingWaits(source?.id ?? HOME, item.id),
  );
  const newLabel = useSyncExternalStore(recent.subscribe, () => rowNewLabel(item, recent.getState().entries, source?.id ?? ""));
  const facts = rowFacts(item, { now, newLabel, done, unsaved, wide: !compact, said });
  const body = (
    <>
      <TitleLine when={facts.when}>
        {item.title}
        {facts.starred && (
          <span className="star-mark" aria-hidden="true">
            <StartIcon name="star" size={12} filled />
          </span>
        )}
      </TitleLine>
      <FactLines facts={facts} compact={compact} />
    </>
  );
  return (
    <li className="lrow" data-current={current || undefined} onContextMenu={openRowMenu}>
      {shared ? (
        <a
          href={shared.url}
          onClick={(e) => {
            if (onlyFirst(e)) recent.opened(shared);
          }}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={facts.label}
          aria-current={current ? "page" : undefined}
        >
          <span className="rtx">{body}</span>
          {!compact && <Thumb item={item} />}
        </a>
      ) : sharedURL ? (
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- the arrow keys go through every row, and its menu opens from there
        <div role="group" className="row" data-row={item.id} tabIndex={tabbable ? 0 : -1} aria-label={facts.label}>
          <span className="rtx">{body}</span>
          {!compact && <Thumb item={item} />}
        </div>
      ) : (
        <Link
          to={foundPath(item.id, foundVersion(item))}
          onClick={onlyFirst}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={facts.label}
          aria-current={current ? "page" : undefined}
        >
          <span className="rtx">{body}</span>
          {!compact && <Thumb item={item} />}
        </Link>
      )}
      {item.archived_by && (
        <Suspense fallback={null}>
          <ArchivedBy item={item} now={now} />
        </Suspense>
      )}
      <RowMenu item={item} />
    </li>
  );
}

export const LibraryRow = memo(ArtifactRow, sameRow);
