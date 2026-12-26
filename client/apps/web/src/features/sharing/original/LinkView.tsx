/** One link: its state with the switch, its address, its choices, who came by it, a new address, and Delete. */
import { useEffect, useState } from "react";
import {
  cameBy,
  deleteShareLink,
  linkAddress,
  readLinkAddress,
  linkHolds,
  newAddressAsk,
  personKey,
  renewShareLink,
  roleLabel,
  setShareLink,
  sharedName,
  sharedPersonLine,
  shareLinkLabels,
  shareLinkState,
  shareLinkStateLine,
  staysLine,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ArtifactSharing, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, Confirm, Switch, useAction } from "@cadenza/ui-web";
import { useLinkCopy } from "./useLinkCopy.ts";
import { copyText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";
import { Cell } from "../Cell.tsx";
import { LinkRow } from "../LinkRow.tsx";
import { ActionError } from "./ActionError.tsx";
import { ChangeLink } from "./ChangeLink.tsx";

const W = S.shareOriginal;
const isConflict = (e: unknown) => e instanceof ApiError && e.kind === "conflict";

export function LinkView({
  link,
  data,
  onPut,
  onPerson,
  onGone,
}: {
  link: ShareLink;
  data: ArtifactSharing;
  /** The link as a change of it answered. */
  onPut: (l: ShareLink) => void;
  onPerson: (key: string) => void;
  /** It is deleted. */
  onGone: () => void;
}) {
  const beginCopy = useLinkCopy();
  const { client, toaster } = useServices();
  const [asking, setAsking] = useState<"change" | "address" | "delete" | null>(null);
  const { id } = link;
  const state = shareLinkState(link);
  const down = state === "taken_down";
  // As it was asked for this state of the link: with a new one it may have moved, also from elsewhere.
  const [known, setKnown] = useState<{ address: string; of?: ShareLink }>({ address: "" });
  const { address } = known;
  const [unread, setUnread] = useState<unknown>(null);
  const [tries, setTries] = useState(0);
  useEffect(() => {
    if (down) return;
    let live = true;
    readLinkAddress(client, id).then(
      (l) => {
        if (!live) return;
        setUnread(null);
        setKnown({ address: l.address ?? "", of: link });
      },
      (e: unknown) => live && setUnread(e),
    );
    return () => {
      live = false;
    };
  }, [client, id, down, link, tries]);
  const check = useAction(async () => {
    const current = beginCopy();
    await linkAddress(client, id, address);
    return current();
  });
  const flip = useAction(async () => onPut(await setShareLink(client, id, { on: state !== "active" })));
  const came = cameBy(link, data.people);
  const holds = linkHolds(link);
  const stays = staysLine(came);
  return (
    <>
      <div className="cell-g">
        <Cell
          line={
            <span className="share-state" data-on={state === "active" ? "" : undefined}>
              {shareLinkLabels[state]}
            </span>
          }
          more={shareLinkStateLine(link)}
        >
          {(state === "active" || state === "off") && (
            <Switch on={state === "active"} label={W.letsIn} disabled={flip.busy} onToggle={() => void flip.run()} />
          )}
        </Cell>
      </div>
      <ActionError error={flip.error ?? check.error} />
      {/* Its room is kept while the address is asked for. */}
      {!down && !unread && (
        <LinkRow
          key={address}
          link={address}
          label={W.address}
          quiet={state !== "active"}
          waits={known.of !== link || state !== "active" || !!data.taken_down || check.busy}
          check={check.run}
        />
      )}
      {/* One that can't be read any more needs a new address. */}
      <ActionError error={unread} onRetry={isConflict(unread) ? undefined : () => setTries((n) => n + 1)} />
      <div className="cell-g">
        <Cell line={holds.line} more={holds.more}>
          {!down && (
            <Button variant="link" onClick={() => setAsking("change")}>
              {W.changeTitle}
            </Button>
          )}
        </Cell>
      </div>
      {came.length > 0 && (
        <section aria-labelledby="link-came">
          <h3 id="link-came" className="share-lbl">
            {W.cameByIt}
          </h3>
          <ul className="cell-g">
            {came.map((p) => (
              <li key={personKey(p)}>
                <Cell line={sharedName(p)} more={sharedPersonLine(p)} onOpen={() => onPerson(personKey(p))}>
                  <span className="share-may">{roleLabel(p.role)}</span>
                </Cell>
              </li>
            ))}
          </ul>
        </section>
      )}
      <div className="cell-g">
        {!down && <Cell line={W.newAddress} more={`${W.newAddressHint} ${stays}`.trim()} onOpen={() => setAsking("address")} />}
        <Cell danger line={W.deleteLink} more={`${W.forGood} ${stays}`.trim()} onOpen={() => setAsking("delete")} />
      </div>
      {asking === "change" && <ChangeLink link={link} onPut={onPut} onClose={() => setAsking(null)} />}
      {asking === "address" && (
        <Confirm
          title="Make a new address?"
          confirmLabel={W.makeAddress}
          onConfirm={async () => {
            const renewed = await renewShareLink(client, id);
            setUnread(null);
            setKnown({ address: renewed.address ?? "" });
            onPut(renewed);
            if (await copyText(renewed.address ?? "")) toaster.show(W.addressMade);
          }}
          onClose={() => setAsking(null)}
        >
          {link.name && <strong className="share-named">{link.name}</strong>}
          {newAddressAsk} {stays}
        </Confirm>
      )}
      {asking === "delete" && (
        <Confirm
          title="Delete this link?"
          confirmLabel={W.deleteLink}
          danger
          onConfirm={async () => {
            await deleteShareLink(client, id);
            toaster.show(W.deleted);
            onGone();
          }}
          onClose={() => setAsking(null)}
        >
          {link.name && <strong className="share-named">{link.name}</strong>}
          {W.deleteAsk} {stays}
        </Confirm>
      )}
    </>
  );
}
