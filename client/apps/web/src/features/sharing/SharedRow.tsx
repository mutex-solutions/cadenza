/**
 * One accepted copy, or a public page somebody told you about, in Shared with you; it opens read-only at its link. What
 * you can do with it is in its ⋯ menu, as in the library.
 */
import { personLabel, receivedLine, receivedTitle } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";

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
  const title = receivedTitle(item);
  return (
    <li className="set-cell share-copy">
      <span className="set-tx">
        {item.link ? <a href={item.link}>{title}</a> : <b>{title}</b>}
        <small>{receivedLine(item.from, item.version, item.what)}</small>
      </span>
      <Menu label={S.library.rowMenu(title)} button={<Icon name="more" />}>
        {(close) => {
          const run = (act: () => void) => () => {
            close();
            act();
          };
          return (
            <>
              <MenuItem onSelect={run(() => onFilter(item.from.id))}>Only from {personLabel(item.from)}</MenuItem>
              <MenuItem onSelect={run(() => onReport(item))}>{S.sharing.report}</MenuItem>
              {onRemove && <MenuItem onSelect={run(() => onRemove(item))}>{S.sharing.remove}</MenuItem>}
            </>
          );
        }}
      </Menu>
    </li>
  );
}
