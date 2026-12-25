/** Share → Send a copy: a private copy of one version for one or several people, and the way to the copies sent. */
import { useState } from "react";
import {
  copiesSentCount,
  limitLine,
  personCopies,
  sendCopies,
  sendVia,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { Select } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Cell } from "./Cell.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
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
  const sending = useSending((people) => sendCopies(client, people, { id, hostId, version }), reload);
  const sent = personCopies(copies);
  return (
    <>
      <p className="dlg-hint">
        A private copy of {version ? `version ${version}` : "the newest version"}, as it is now. It does not change when you write on.
        {note ? ` ${note}` : ""}
      </p>
      <PeopleForm
        sending={sending}
        label="Email or @handle"
        lately={!hostId && here.mode === "public"}
        limit={limitLine(sending.people, hostId, left)}
      >
        {pick && <Select label="Through" value={hostId} onChange={setHostId} options={via} />}
      </PeopleForm>
      <p className="note">Someone new sees who sends it and what kind of thing it is, and accepts it first.</p>
      {sent.length > 0 && (
        <div className="cell-g">
          <Cell line="Copies sent" more={copiesSentCount(sent)} onOpen={onCopies} />
        </div>
      )}
    </>
  );
}
