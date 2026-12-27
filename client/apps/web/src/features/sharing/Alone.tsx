/** A home server has room for one person. Share says so where people would be typed, with the servers to connect instead. */
import { aloneRows, type ShareCopies, type ShareSource } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ConnectRow } from "./ConnectRow.tsx";

export function Alone({ here, hosts, onConnected }: { here: ShareSource; hosts: ShareCopies["hosts"]; onConnected: () => void }) {
  return (
    <>
      <p className="dlg-hint">{S.shareOriginal.alone(here.name)}</p>
      <ul className="share-list">
        {aloneRows(here, hosts).map((r) => (
          <ConnectRow key={r.hosted ? "hosted" : "another"} row={r} onConnected={onConnected} />
        ))}
      </ul>
    </>
  );
}
