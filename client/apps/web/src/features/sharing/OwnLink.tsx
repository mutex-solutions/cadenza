/** The artifact's own address, for its owner: available even when Share cannot load. */
import { ownLink, type ShareSource } from "@cadenza/app-state";
import { Cell } from "./Cell.tsx";
import { CopyAddress } from "./CopyAddress.tsx";

export function OwnLink({ link, here }: { link: string; here: ShareSource }) {
  const { title, line } = ownLink(here);
  return (
    <div className="cell-g">
      <Cell line={title} more={line}>
        <CopyAddress link={link} label="Copy the link for yourself" />
      </Cell>
    </div>
  );
}
