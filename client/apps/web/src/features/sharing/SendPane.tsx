/** Share → Send a copy: a private copy of one version for one or several people, and the way to the copies sent. */
import { useState } from "react";
import {
  addressOf,
  copiesSentCount,
  hasEmails,
  limitLine,
  openInviteLine,
  personCopies,
  sendCopies,
  sendVia,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { ErrorText, Select } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Cell } from "./Cell.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
import { useHostCan } from "./useHostCan.ts";
import { useSending } from "./useSending.ts";

export function SendPane({
  what,
  here,
  data: { hosts, copies, left },
  onCopies,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  onCopies: () => void;
}) {
  const { client } = useServices();
  const { id, version, note, reload } = what;
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const server = via.find((v) => v.value === hostId)?.label ?? here.name;
  const sending = useSending((people, line) => sendCopies(client, people, { id, hostId, chosen, version, line }), reload, {
    at: hostId,
    name: server,
    host: hostId,
  });
  // An email address can become an invite, so it waits for what the other server does with those.
  const { can, error, retry } = useHostCan(hostId || undefined);
  const invites = !!hostId && hasEmails(sending.people);
  const limits = [limitLine(sending.people, hostId, left), invites && can && !can.matchEmail && openInviteLine(server)];
  const sent = personCopies(copies);
  return (
    <>
      <p className="dlg-hint">
        A private copy of {version ? `version ${version}` : "the newest version"}, as it is now. It does not change when you write on.
        {note ? ` ${note}` : ""}
      </p>
      <PeopleForm
        sending={sending}
        here={addressOf(here.url)}
        choice={pick}
        lately={!hostId && here.mode === "public"}
        limit={limits.filter(Boolean).join(" ")}
        disabled={invites && !can}
      >
        {pick && <Select label="Through" value={hostId} onChange={setHostId} options={via} />}
      </PeopleForm>
      {invites && <ErrorText error={error} onRetry={retry} />}
      <p className="note">Someone new sees who sends it and what kind of thing it is, and accepts it first.</p>
      {sent.length > 0 && (
        <div className="cell-g">
          <Cell line="Copies sent" more={copiesSentCount(sent)} onOpen={onCopies} />
        </div>
      )}
    </>
  );
}
