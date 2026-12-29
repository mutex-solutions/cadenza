/**
 * One accepted copy, a public page somebody told you about, or an artifact opened to you, in Shared with you. The first
 * two open read-only at their link, an artifact like your own. What you can do with it is in its ⋯ menu, as in the library.
 */
import { givenLine, leaveWords, personLabel, receivedLine, receivedTitle, wrapLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { artifactAction } from "../../app/actions.ts";
import { artifactPath, Link, navigate } from "../../app/router.tsx";
import { useCopyPage } from "../../app/useCopyPage.ts";

export function SharedRow({
  item,
  mixed = false,
  onFilter,
  onReport,
  onRemove,
}: {
  item: SharedItem;
  /** Artifacts themselves can be in the list too, so a copy says that it is one. */
  mixed?: boolean;
  onFilter: (personId: string) => void;
  onReport: (item: SharedItem) => void;
  /** Takes it out of the library; absent on a server that can't. */
  onRemove?: (item: SharedItem) => void;
}) {
  const title = receivedTitle(item);
  const original = item.what === "original";
  const page = useCopyPage(item.link);
  return (
    <li className="set-cell share-copy">
      <span className="set-tx">
        {original ? <Link to={artifactPath(item.id)}>{title}</Link> : page ? <a href={page.url}>{title}</a> : <b>{title}</b>}
        <small>{wrapLine(mixed ? givenLine(item) : receivedLine(item.from, item.version, item.what))}</small>
      </span>
      <Menu label={S.libraryLater.rowMenu(title)} button={<Icon name="more" />}>
        {(close) => {
          const run = (act: () => void) => () => {
            close();
            act();
          };
          return (
            <>
              <MenuItem onSelect={run(() => onFilter(item.from.id))}>Only from {personLabel(item.from)}</MenuItem>
              {original && <MenuItem onSelect={run(() => navigate(artifactAction(item.id, "leave")))}>{leaveWords.action}</MenuItem>}
              {!original && <MenuItem onSelect={run(() => onReport(item))}>{S.sharing.report}</MenuItem>}
              {!original && onRemove && <MenuItem onSelect={run(() => onRemove(item))}>{S.sharing.remove}</MenuItem>}
            </>
          );
        }}
      </Menu>
    </li>
  );
}
