import { drawingWaits, HOME, onUnsaved } from "../../app/unsentWords.ts";
import { memo, Suspense, useEffect, useReducer, useState, useSyncExternalStore, type MouseEvent } from "react";
import {
  accessLabel,
  agentLabel,
  foundVersion,
  isOwn,
  linkOpened,
  onlyInvited,
  publicSign,
  peopleLine,
  rowLabel,
  rowNeed,
  rowThumb,
  rowVerdict,
  rowNewLabel,
  rowLine,
  shortAgo,
  spokenAccess,
  lineParts,
  wrapLine,
  type RowItem,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { AccessSign } from "../../app/AccessSign.tsx";
import { Icon } from "@cadenza/ui-web";
import { foundPath, Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { lazy } from "../../app/lazy.ts";
import { byItself } from "../../app/staleChunks.ts";
import { RowMenu } from "./lazy.tsx";
import { openRowMenu } from "./rowEl.ts";

// Only Archived shows it, so it loads there.
const ArchivedBy = lazy(() => import("./ArchivedBy.tsx"), byItself());

export interface LibraryRowProps {
  item: RowItem;
  /** A session heading above already names the agent and machine. */
  agentInHeading: boolean;
  /** The sidebar's one-line rows: no "what it is" line. */
  compact: boolean;
  /** The artifact open beside the sidebar. */
  current: boolean;
  /** The row that takes Tab (the library is one Tab stop; arrows move inside). */
  tabbable: boolean;
  now: number;
  /** Answered under Needs you: it keeps its place until the order is made new. */
  done?: boolean;
}

/** The second click of a double click on "Show 5 more" lands on the row that came under the pointer: it opens nothing. */
function onlyFirst(e: MouseEvent): boolean {
  if (e.detail > 1) e.preventDefault();
  return e.detail <= 1;
}

const NEED_ICONS = { needs: "needs", key: "key", share: "send", users: "people" } as const;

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
    a.agentInHeading === b.agentInHeading &&
    a.compact === b.compact &&
    a.current === b.current &&
    a.tabbable === b.tabbable &&
    a.done === b.done &&
    (a.now === b.now || (sameTime(item.updated_at) && sameTime(item.published_by?.at) && sameTime(item.archived_by?.at)))
  );
}

const LONGEST_TIMER = 2 ** 31 - 1;

/** The row's public sign, drawn again at the moment its last open page ends. */
function usePublicSign(item: LibraryRowProps["item"]) {
  const [, again] = useReducer((n: number) => n + 1, 0);
  const until = item.public_until ?? 0;
  useEffect(() => {
    const left = until - Date.now();
    if (left <= 0 || left > LONGEST_TIMER) return;
    const timer = setTimeout(again, left);
    return () => clearTimeout(timer);
  }, [until]);
  return publicSign(item);
}

/** One artifact: title, what it is, what it needs or who can read it, when, and a thumbnail. */
function ArtifactRow({ item, agentInHeading, compact, current, tabbable, now, done = false }: LibraryRowProps) {
  const need = rowNeed(item);
  const { open, by } = usePublicSign(item);
  const access = accessLabel(item);
  const verdict = done ? S.library.done : rowVerdict(item);
  const from = !need && !verdict && onlyInvited(item) ? "" : peopleLine(item);
  const [name, role] = need || verdict ? [wrapLine(from), ""] : lineParts(from);
  const what = rowLine(item, true);
  // "Agents on macbook" names the computer already.
  const named = !need && !verdict && item.access?.mode === "machine" && item.access.machine === item.machine;
  const place = agentInHeading || isOwn(item) || named ? "" : item.machine;
  const sharedURL = item.author === "shared" ? item.shared_url : undefined;
  const { recent, source } = useServices();
  const unsaved = useSyncExternalStore(
    onUnsaved,
    () => (item.kind === "drawing" || item.kind === "canvas") && drawingWaits(source?.id ?? HOME, item.id),
  );
  const newLabel = useSyncExternalStore(recent.subscribe, () => rowNewLabel(item, recent.getState().entries, source?.id ?? ""));
  const label = [
    rowLabel(item, agentInHeading, now, what),
    done && S.library.done,
    !need && !verdict && spokenAccess(access),
    unsaved && "not saved",
    newLabel,
  ]
    .filter(Boolean)
    .join(", ");
  const body = (
    <>
      <span className="ttl">
        {newLabel && <i className="new-dot" title={newLabel} />}
        {item.title}
        {!sharedURL && item.starred && compact && (
          <span className="star-mark" aria-hidden="true">
            <Icon name="star" size={12} filled />
          </span>
        )}
      </span>
      {!compact && what && (
        <span className="what">
          {what}
          {unsaved && " · not saved"}
        </span>
      )}
      <span className="meta" aria-hidden="true">
        {compact && unsaved && <span>not saved</span>}
        {need ? (
          <span className="flag">
            <Icon name={NEED_ICONS[need.icon]} size={14} />
            <span>{need.text}</span>
          </span>
        ) : verdict ? (
          <span className="verdict">
            <Icon name="check" size={14} />
            <span>{verdict}</span>
          </span>
        ) : (
          access && (
            <span className="acc">
              <AccessSign words={access} size={14} />
              <span>{access}</span>
            </span>
          )
        )}
        {from && (
          <span className="acc from">
            <Icon name="people" size={14} />
            <span>{name}</span>
            {role && <span> {role}</span>}
          </span>
        )}
        <span className="when">{shortAgo(item.updated_at, now)}</span>
        {place && <span className="place">{place}</span>}
        {open && !by && (
          <span className="pub" title="Public">
            <Icon name="globe" size={14} />
          </span>
        )}
      </span>
      {by && (
        <span className="meta pubm" aria-hidden="true">
          <Icon name="globe" size={13} />
          <span>
            Published by {agentLabel(by.agent)} · {shortAgo(by.at, now)}
          </span>
        </span>
      )}
    </>
  );
  return (
    <li className="lrow" data-current={current || undefined} onContextMenu={openRowMenu}>
      {sharedURL ? (
        <a
          href={sharedURL}
          onClick={(e) => {
            if (!onlyFirst(e)) return;
            const link = linkOpened(sharedURL, item.title);
            if (link) recent.opened(link);
          }}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={label}
          aria-current={current ? "page" : undefined}
        >
          <span className="rtx">{body}</span>
          {!compact && <Thumb item={item} />}
        </a>
      ) : (
        <Link
          to={foundPath(item.id, foundVersion(item))}
          onClick={onlyFirst}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={label}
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
