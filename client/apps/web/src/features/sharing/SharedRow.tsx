/** One accepted copy in Shared with you; it opens read-only at its link. */
import { sharedLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { Button } from "@cadenza/ui-web";

export function SharedRow({ item, onFilter }: { item: SharedItem; onFilter: (personId: string) => void }) {
  return (
    <li className="set-cell">
      <span className="set-tx">
        {item.link ? <a href={item.link}>{sharedLine(item)}</a> : <span>{sharedLine(item)}</span>}
        <small>Read-only · v{item.version}</small>
      </span>
      <Button small onClick={() => onFilter(item.from.id)}>
        Only from {item.from.name || `@${item.from.handle}`}
      </Button>
    </li>
  );
}
