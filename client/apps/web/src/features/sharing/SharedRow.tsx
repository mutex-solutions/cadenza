/** One accepted copy, or a public page somebody told you about, in Shared with you; it opens read-only at its link. */
import { receivedLine, sharedLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button } from "@cadenza/ui-web";

export function SharedRow({
  item,
  onFilter,
  onReport,
  onRemove,
}: {
  item: SharedItem;
  onFilter: (personId: string) => void;
  onReport: (item: SharedItem) => void;
  /** Takes it out of the library; absent on a server that can't. */
  onRemove?: (item: SharedItem) => void;
}) {
  return (
    <li className="set-cell share-copy">
      <span className="set-tx">
        {item.link ? <a href={item.link}>{sharedLine(item)}</a> : <span>{sharedLine(item)}</span>}
        <small>{receivedLine(item)}</small>
      </span>
      <Button small onClick={() => onFilter(item.from.id)}>
        Only from {item.from.name || `@${item.from.handle}`}
      </Button>
      <Button small aria-label={`${S.sharing.report} ${item.title || "Untitled"}`} onClick={() => onReport(item)}>
        {S.sharing.report}
      </Button>
      {onRemove && (
        <Button small aria-label={`${S.sharing.remove}: ${item.title || "Untitled"}`} onClick={() => onRemove(item)}>
          {S.sharing.remove}
        </Button>
      )}
    </li>
  );
}
