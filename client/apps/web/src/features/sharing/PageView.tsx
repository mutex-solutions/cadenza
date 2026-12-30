/** One public page: its state with the switch, its link, its choices, Reset link, and Unpublish. */
import { useState } from "react";
import {
  endLine,
  holdsLine,
  FINISH_FIRST,
  resetPageAsk,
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
import { HostRetry } from "./HostRetry.tsx";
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
  /** Its link was reset. */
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
          {open && !can?.setPages && state !== "ended" && <span className="sw share-space" aria-hidden="true" />}
          {can?.setPages && state !== "ended" && (
            <Switch
              on={state === "active"}
              label="Anyone with the link"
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
      {page.link && <LinkRow key={page.link} link={page.link} label="Link" />}
      {open && (
        <div className="cell-g">
          <Cell line={endLine(page.ends_at)} more={`version ${page.version} · ${holdsLine({ sync: page.sync === "auto" })}`}>
            <Button variant="link" onClick={() => setAsking("change")}>
              Change
            </Button>
          </Cell>
          {page.behind > 0 && <Cell line={`Update to version ${newest}`} disabled={act.busy} onOpen={() => void act.run(update)} />}
        </div>
      )}
      <div className="cell-g">
        {open && (
          <div className="share-slot">
            <div className="cell" aria-hidden={!can || can.setPages}>
              <span className="note" data-line={can && !can.setPages ? undefined : OLD_HOST}>
                {can && !can.setPages && OLD_HOST}
              </span>
            </div>
            <HostRetry error={error} retry={retry} />
            {can?.setPages && <Cell line="Reset link" onOpen={() => setAsking("address")} />}
          </div>
        )}
        <Cell danger={!last.onlyHere} line={last.action} more={last.line} onOpen={() => setAsking("unpublish")} />
      </div>
      <ErrorText error={act.error ?? unread} />
      {asking === "change" && <ChangePage page={page} onChanged={onChanged} onClose={() => setAsking(null)} />}
      {asking === "address" && (
        <Confirm
          title="Reset this link?"
          confirmLabel="Reset link"
          onConfirm={async () => {
            await renewPage(client, page).then(onMoved).finally(onChanged);
          }}
          onClose={() => setAsking(null)}
        >
          {named}
          {resetPageAsk}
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
