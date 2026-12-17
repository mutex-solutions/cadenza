import type { MouseEvent } from "react";
import { rowFlag, rowLabel, rowWhat, shortAgo } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { Icon } from "@cadenza/ui-web";
import { artifactPath, Link } from "../../app/router.tsx";
import { RowMenu } from "./RowMenu.tsx";

export interface LibraryRowProps {
  item: LibraryItem;
  /** A session heading above already names the agent and machine. */
  agentInHeading: boolean;
  /** The sidebar's one-line rows: no "what it is" line. */
  compact: boolean;
  /** The artifact open beside the sidebar. */
  current: boolean;
  /** The row that takes Tab (the library is one Tab stop; arrows move inside). */
  tabbable: boolean;
  now: number;
}

/** Right-clicking a row opens its ⋯ menu instead of the browser's (test guide lib-rowmenu). */
function openRowMenu(e: MouseEvent<HTMLLIElement>) {
  const more = e.currentTarget.querySelector<HTMLButtonElement>(".row-more");
  if (!more) return;
  e.preventDefault();
  if (more.getAttribute("aria-expanded") !== "true") more.click();
}

/** One artifact: title, what it is, what it needs, when (plan 5.1). No letters, no thumbnails. */
export function LibraryRow({ item, agentInHeading, compact, current, tabbable, now }: LibraryRowProps) {
  const flag = rowFlag(item, agentInHeading);
  const what = rowWhat(item);
  const place = agentInHeading || item.author === "yours" ? "" : item.machine;
  const sharedURL = item.author === "shared" ? item.shared_url : undefined;
  const label = rowLabel(item, agentInHeading, now);
  const body = (
    <>
      <span className="ttl">
        {item.title}
        {!sharedURL && item.starred && compact && (
          <span className="star-mark" aria-hidden="true">
            <Icon name="star" size={12} filled />
          </span>
        )}
      </span>
      {!compact && what && <span className="what">{what}</span>}
      <span className="meta" aria-hidden="true">
        {flag && (
          <span className="flag">
            <Icon name="needs" size={14} />
            {flag}
          </span>
        )}
        <span className="when">{shortAgo(item.updated_at, now)}</span>
        {place && <span className="place">{place}</span>}
      </span>
    </>
  );
  return (
    <li className="lrow" data-current={current || undefined} onContextMenu={openRowMenu}>
      {sharedURL ? (
        <a
          href={sharedURL}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={label}
          aria-current={current ? "page" : undefined}
        >
          {body}
        </a>
      ) : (
        <Link
          to={artifactPath(item.id)}
          className="row"
          data-row={item.id}
          tabIndex={tabbable ? 0 : -1}
          aria-label={label}
          aria-current={current ? "page" : undefined}
        >
          {body}
        </Link>
      )}
      <RowMenu item={item} />
    </li>
  );
}
