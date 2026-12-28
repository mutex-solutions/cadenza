import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, Menu } from "@cadenza/ui-web";
import { RowMenuItems } from "./RowMenuItems.tsx";

/** A row's ⋯ menu. */
export function RowMenu({ item }: { item: LibraryItem }) {
  return (
    <Menu label={S.libraryLater.rowMenu(item.title)} button={<Icon name="more" />} buttonClass="ibtn row-more" tabIndex={-1}>
      {(close) => <RowMenuItems item={item} close={close} />}
    </Menu>
  );
}
