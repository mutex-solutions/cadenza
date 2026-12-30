/** Share → Send a copy: a private copy of one version for one or several people, and the way to the copies sent. */
import { useState } from "react";
import {
  addressOf,
  copiesSentCount,
  copiesTitle,
  hasEmails,
  openInviteLine,
  personCopies,
  sendCopies,
  accountFirstLine,
  nobodyToSend,
  limitLine,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useCopyLink } from "./useCopyLink.tsx";
import { picturesStored } from "../../app/drawnPictures.ts";
import { HostSelect } from "./HostSelect.tsx";
import { useServices } from "../../app/services.tsx";
import { Alone } from "./Alone.tsx";
import { Cell } from "./Cell.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
import { HostRetry } from "./HostRetry.tsx";
import { useQuietSpace } from "./useQuietSpace.ts";
import { useHostCan } from "./useHostCan.ts";
import { useSending } from "./useSending.ts";
import type { ViaNow } from "./useVia.ts";

export function SendPane({
  what,
  here,
  data,
  via,
  onCopies,
  allowLinks,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  /** Where copies go through. */
  via: ViaNow;
  onCopies: () => void;
  allowLinks: boolean;
}) {
  const { client, sources } = useServices();
  const { hosts, copies } = data;
  const { id, version, note, reload } = what;
  const { options, hostId, chosen, name: server, pick, gone, current, setHostId } = via;
  const sending = useSending(
    async (people, line) =>
      gone ? undefined : sendCopies(client, people, { id, hostId, chosen, current, version, line, first: picturesStored }),
    reload,
    {
      at: hostId,
      name: server,
      host: hostId,
      chosen,
    },
  );
  // An email address can become an invite, so it waits for what the other server does with those.
  const { can, error, retry } = useHostCan(gone ? undefined : hostId || undefined);
  const invites = !!hostId && hasEmails(sending.people);
  // Keep room for the warning only if an address was typed before Via answered.
  const [waitingFor, setWaitingFor] = useState("");
  const early = invites && (!can || waitingFor === hostId) ? hostId : "";
  if (early !== waitingFor) setWaitingFor(early);
  const warning = invites && can && !can.matchEmail && openInviteLine(server);
  const sent = personCopies(copies);
  const offer = allowLinks && (hostId ? can?.copyLinks : here.mode === "public");
  const link = useCopyLink(what, hostId, sending.line, sending.busy, !offer);
  const { start, reserve } = useQuietSpace(allowLinks && !!hostId && !gone && !can);
  const problem = <HostRetry subject="Via" error={error} retry={retry} />;
  const out = sent.length > 0 && (
    <div className="cell-g">
      <Cell line={copiesTitle(sent)} more={copiesSentCount(sent)} onOpen={onCopies} />
    </div>
  );
  if (nobodyToSend(here, hosts))
    return (
      <>
        <Alone here={here} hosts={hosts} onConnected={reload} />
        {out}
      </>
    );
  return (
    <>
      <p className="dlg-hint">
        {sources.getState().sources.length > 0 && <span>From {here.name}. </span>}They get a read-only copy of{" "}
        {version ? `version ${version}` : "the newest version"}. Later changes aren't sent automatically.
        {note ? ` ${note}` : ""}
      </p>
      <PeopleForm
        sending={sending}
        here={addressOf(here.url)}
        choice={pick}
        lately={!hostId && here.mode === "public"}
        limit={
          warning ||
          (early ? (
            <span className="share-space" aria-hidden="true" data-line={openInviteLine(server)} />
          ) : (
            limitLine(sending.people, hostId, data.left)
          ))
        }
        hint={accountFirstLine(sending.people, hostId, data)}
        disabled={gone || (invites && !can) || link.busy}
        server={addressOf(hosts.find((h) => h.id === hostId)?.url ?? "")}
        beside={
          offer
            ? link.button
            : reserve && (
                <span aria-hidden="true" className="btn share-space">
                  {S.shareOriginal.copyLink}
                </span>
              )
        }
      >
        {pick && <HostSelect label="Via" value={hostId} gone={gone} onChange={setHostId} options={options} disabled={link.busy} />}
        {(offer || reserve) && (
          <div ref={start} className="share-slot">
            <div className="share-options" inert={!offer} aria-hidden={!offer}>
              {link.fields}
            </div>
            {problem}
          </div>
        )}
      </PeopleForm>
      {offer && link.result}
      {!offer && !reserve && problem}
      <p className="note">{S.shareOriginal.accept}</p>
      {out}
    </>
  );
}
