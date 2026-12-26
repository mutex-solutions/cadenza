/** One public page: its state with the switch, its address, its choices, a new address, and Unpublish. */
import { useState } from "react";
import {
  endLine,
  FINISH_FIRST,
  newAddressAsk,
  OLD_HOST,
  pageState,
  pageStateLabels,
  pageStateLine,
  renewPage,
  setPage,
  shareAgain,
  unpublishWords,
  type pagePlace,
  type ShareSource,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Cell } from "./Cell.tsx";
import { ChangePage } from "./ChangePage.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { useHostCan } from "./useHostCan.ts";

export function PageView({
  page,
  place,
  here,
  waits,
  error: unread,
  onMoved,
  onChanged,
  onGone,
}: {
  page: SentCopy;
  place: ReturnType<typeof pagePlace>;
  here: ShareSource;
  /** Another page has to be finished first: Try again would finish that one. */
  waits: boolean;
  /** Why the list can't be read. */
  error: unknown;
  /** It has a new address. */
  onMoved: (page: SentCopy) => void;
  onChanged: () => void;
  /** It is unpublished: there is nothing left to show. */
  onGone: () => void;
}) {
  const { client } = useServices();
  const [asking, setAsking] = useState<"change" | "address" | "unpublish" | null>(null);
  const act = useAction(async (f: () => Promise<unknown>) => {
    try {
      await f();
    } finally {
      onChanged();
    }
  });
  const state = pageState(page);
  // Taken down, never confirmed, or on a server that is not connected any more: it can only be unpublished.
  const open = !place.disconnected && (state === "active" || state === "off" || state === "ended");
  const { can, error, retry } = useHostCan(open ? page.host_id : undefined);
  const last = unpublishWords(place, here);
  // Whole, under the question: two pages can begin alike.
  const named = page.name ? <strong className="share-named">{page.name}</strong> : null;
  const newest = page.version + page.behind;
  const update = () => client.call("copy-update", { params: { id: page.id } });
  return (
    <>
      <div className="cell-g">
        <Cell
          line={
            <span className="share-state" data-on={state === "active" ? "" : undefined}>
              {pageStateLabels[state]}
            </span>
          }
          more={place.disconnected && state !== "taken_down" ? `${place.name} is not connected any more.` : pageStateLine(page)}
        >
          {can?.setPages && state !== "ended" && (
            <Switch
              on={state === "active"}
              label="Anybody can open it"
              disabled={act.busy}
              onToggle={() => void act.run(() => setPage(client, page.id, { on: state !== "active" }))}
            />
          )}
          {state === "unconfirmed" && !place.disconnected && !waits && (
            <Button small busy={act.busy} onClick={() => void act.run(() => shareAgain(client, page))}>
              Try again
            </Button>
          )}
        </Cell>
      </div>
      {waits && <p className="note">{FINISH_FIRST}</p>}
      {page.link && <LinkRow key={page.link} link={page.link} label="Address" />}
      {open && (
        <div className="cell-g">
          <Cell line={endLine(page.ends_at)} more={`version ${page.version} · Keep up to date is ${page.sync === "auto" ? "on" : "off"}`}>
            <Button variant="link" onClick={() => setAsking("change")}>
              Change
            </Button>
          </Cell>
          {page.behind > 0 && <Cell line={`Update to version ${newest}`} disabled={act.busy} onOpen={() => void act.run(update)} />}
        </div>
      )}
      {can && !can.setPages && <p className="note">{OLD_HOST}</p>}
      <div className="cell-g">
        {can?.setPages && <Cell line="New address" more="The old one stops." onOpen={() => setAsking("address")} />}
        <Cell danger={!last.onlyHere} line={last.action} more={last.line} onOpen={() => setAsking("unpublish")} />
      </div>
      <ErrorText error={act.error ?? unread} />
      <ErrorText error={error} onRetry={retry} />
      {asking === "change" && <ChangePage page={page} onChanged={onChanged} onClose={() => setAsking(null)} />}
      {asking === "address" && (
        <Confirm
          title="Make a new address?"
          confirmLabel="Make a new address"
          onConfirm={async () => {
            await renewPage(client, page).then(onMoved).finally(onChanged);
          }}
          onClose={() => setAsking(null)}
        >
          {named}
          {newAddressAsk}
        </Confirm>
      )}
      {asking === "unpublish" && (
        <Confirm
          title={last.title}
          confirmLabel={last.action}
          danger={!last.onlyHere}
          onConfirm={async () => {
            await client.call("copy-remove", { params: { id: page.id } });
            onChanged();
            onGone();
          }}
          onClose={() => setAsking(null)}
        >
          {named}
          {last.ask}
        </Confirm>
      )}
    </>
  );
}
