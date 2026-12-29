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
  sendVia,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useCopyLink } from "./useCopyLink.tsx";
import { ErrorText } from "@cadenza/ui-web";
import { picturesStored } from "../../app/drawnPictures.ts";
import { HostSelect } from "./HostSelect.tsx";
import { useServices } from "../../app/services.tsx";
import { Alone } from "./Alone.tsx";
import { Cell } from "./Cell.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
import { useHostCan } from "./useHostCan.ts";
import { useSending } from "./useSending.ts";

export function SendPane({
  what,
  here,
  data,
  onCopies,
  allowLinks,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  onCopies: () => void;
  allowLinks: boolean;
}) {
  const { client, sources } = useServices();
  const { hosts, copies } = data;
  const { id, version, note, reload } = what;
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick, gone } = viaChoice(via, chosen);
  const server = via.find((v) => v.value === hostId)?.label ?? here.name;
  const sending = useSending(
    async (people, line) => (gone ? undefined : sendCopies(client, people, { id, hostId, chosen, version, line, first: picturesStored })),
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
  const limits = [limitLine(sending.people, hostId, data.left), invites && can && !can.matchEmail && openInviteLine(server)];
  const sent = personCopies(copies);
  const link = useCopyLink(what, hostId, sending.line, sending.busy);
  const offer = allowLinks && (hostId ? can?.copyLinks : here.mode === "public");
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
        limit={limits.filter(Boolean).join(" ")}
        hint={accountFirstLine(sending.people, hostId, data)}
        disabled={gone || (invites && !can) || link.busy}
        beside={offer && link.button}
      >
        {pick && <HostSelect label="Via" value={hostId} gone={gone} onChange={setHostId} options={via} disabled={link.busy} />}
        {offer && link.fields}
      </PeopleForm>
      {offer && link.result}
      {invites && <ErrorText error={error} onRetry={retry} />}
      <p className="note">{S.shareOriginal.accept}</p>
      {out}
    </>
  );
}
