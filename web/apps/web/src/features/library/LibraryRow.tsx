import { rowFlag, rowLabel, rowWhat, shortAgo } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { artifactPath, Link } from "../../app/router.tsx";
import { Icon } from "../../components/Icon.tsx";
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

/** One artifact: title, what it is, what it needs, when (plan 5.1). No letters, no thumbnails. */
export function LibraryRow({ item, agentInHeading, compact, current, tabbable, now }: LibraryRowProps) {
  const flag = rowFlag(item, agentInHeading);
  const what = rowWhat(item);
  const place = agentInHeading || item.author === "yours" ? "" : item.machine;
  return (
    <li className="lrow" data-current={current || undefined}>
      <Link
        to={artifactPath(item.id)}
        className="row"
        data-row={item.id}
        tabIndex={tabbable ? 0 : -1}
        aria-label={rowLabel(item, agentInHeading, now)}
        aria-current={current ? "page" : undefined}
      >
        <span className="ttl">
          {item.title}
          {item.starred && compact && (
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
      </Link>
      <RowMenu item={item} />
    </li>
  );
}
