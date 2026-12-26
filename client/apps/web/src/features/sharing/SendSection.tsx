/** Share → Send a copy, on an older server: one or several, by @handle or email, then the copies people have. Via shows only with a choice. */
import { useRef, useState } from "react";
import { limitLine, personCopies, sendCopies, sendLabel, sendVia, viaChoice, type ShareCopies, type ShareSource } from "@cadenza/app-state";
import { ErrorText, Select } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { PeopleField } from "./PeopleField.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";
import { useSending } from "./useSending.ts";

export function SendSection({
  id,
  here,
  data: { hosts, copies, left },
  version,
  onDone,
}: {
  id: string;
  here: ShareSource;
  data: ShareCopies;
  /** The version on screen to freeze; omitted means the latest. */
  version?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const { people, busy, submit, nobody, press, sent, failed } = useSending(
    (list) => sendCopies(client, list, { id, hostId, version }),
    onDone,
    { at: hostId, name: via.find((v) => v.value === hostId)?.label ?? here.name },
  );
  const input = useRef<HTMLInputElement>(null);
  return (
    <section className="share-sec" aria-labelledby="share-send">
      <h3 id="share-send" className="share-lbl">
        Send a copy
      </h3>
      <form className="cz-dest" onSubmit={(e) => void submit(e)}>
        <div className="cz-send-row">
          <PeopleField people={people} label="Email or @handle" input={input} />
          <button
            type="submit"
            className="btn pri"
            disabled={busy || nobody}
            // The keyboard stays in the form when the button goes grey.
            onClick={(e) => !e.detail && input.current?.focus()}
          >
            {busy ? "Sending…" : sendLabel(people.count())}
          </button>
        </div>
        <p className="share-line" role="status">
          {limitLine(people, hostId, left)}
        </p>
        <p className="share-line">
          <small>They get a read-only copy. Someone new gets a request first.</small>
        </p>
        {pick && <Select label="Via" value={hostId} onChange={setHostId} options={via} />}
        <span className="sr-only" role="status">
          {sent}
        </span>
        {/* A new one for each press, so the same refusal comes into view again. */}
        <ErrorText key={press} error={failed} />
      </form>
      {personCopies(copies).length > 0 && (
        <ul className="share-list" aria-label="Copies people have">
          {personCopies(copies).map((c) => (
            <PersonCopyCard key={c.id} copy={c} here={here} hosts={hosts} onChanged={onDone} />
          ))}
        </ul>
      )}
    </section>
  );
}
