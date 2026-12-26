/** Share → Send to a person: one or several, by @handle or email, then the copies people have. Via shows only with a choice. */
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import {
  limitLine,
  copiesNotSentLine,
  PeopleList,
  personCopies,
  readRecipient,
  sendCopies,
  sendLabel,
  sendVia,
  copiesSentLine,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { ErrorText, Select } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { PeopleField } from "./PeopleField.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";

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
  const { client, toaster } = useServices();
  const [people] = useState(() => new PeopleList(readRecipient));
  const { busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [result, setResult] = useState({ sent: "", failed: "", typed: "", press: 0 });
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const input = useRef<HTMLInputElement>(null);
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const done = await sendCopies(client, people, { id, hostId, version });
    if (!done) return;
    onDone();
    const now = { sent: copiesSentLine(done), failed: copiesNotSentLine(done), typed: people.getState().typed };
    if (open.current) setResult(({ press }) => ({ ...now, press: press + 1 }));
    else if (done.failed.length) toaster.show(copiesNotSentLine(done, true));
  };
  return (
    <section className="share-sec" aria-labelledby="share-send">
      <h3 id="share-send" className="share-lbl">
        Send to a person
      </h3>
      <form className="cz-dest" onSubmit={(e) => void submit(e)}>
        <div className="cz-send-row">
          <PeopleField people={people} label="Email or @handle" input={input} />
          <button
            type="submit"
            className="btn pri"
            disabled={busy || !(typed || people.count())}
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
          {!busy && !result.failed && result.sent}
        </span>
        {/* A new one for each press, so the same refusal comes into view again. It goes once something else is typed. */}
        <ErrorText key={result.press} error={!busy && (!typed || typed === result.typed) && result.failed} />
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
