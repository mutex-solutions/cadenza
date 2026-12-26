/** Share → Send a copy: one or several, by @name or email, then the copies people have. Via shows only with a choice. */
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import {
  addressOf,
  limitLine,
  copiesNotSentLine,
  NameLine,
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
import { S } from "@cadenza/strings";
import { ErrorText, Select } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";
import { useOffers } from "../names/useOffers.tsx";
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
  const [line] = useState(() => new NameLine(client));
  const { field } = useSyncExternalStore(line.subscribe, line.getState);
  const offers = useOffers({
    typed,
    on: !hostId,
    onlyKnown: field === "known",
    server: pick ? addressOf(here.url) : undefined,
    onPick: (name) => people.choose(name),
  });
  const input = useRef<HTMLInputElement>(null);
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    offers.close();
    const done = await sendCopies(client, people, { id, hostId, chosen, version, line });
    if (!done) return;
    onDone();
    const now = { sent: copiesSentLine(done), failed: copiesNotSentLine(done), typed: people.getState().typed };
    if (open.current) setResult(({ press }) => ({ ...now, press: press + 1 }));
    else if (done.failed.length) toaster.show(copiesNotSentLine(done, true));
  };
  return (
    <section className="share-sec" aria-labelledby="share-send">
      <h3 id="share-send" className="share-lbl">
        Send a copy
      </h3>
      <form className="cz-dest" onSubmit={(e) => void submit(e)}>
        {/* Before the button that makes the name live. */}
        <SeenAs line={line} kind="send" host={hostId} here={addressOf(here.url)} />
        <div className="cz-send-row">
          <PeopleField people={people} label={S.names.recipient} input={input} offers={offers} />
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
        {offers.list}
        <p className="share-line" role="status">
          {limitLine(people, hostId, left)}
        </p>
        {/* The open list may have a note of its own; one at a time. */}
        {!(offers.list && field === "known") && (
          <p className="share-line">
            <small>They get a read-only copy. Someone new gets a request first.</small>
          </p>
        )}
        {pick && <Select label="Via" value={hostId} onChange={setHostId} options={via} disabled={busy} />}
        <span className="sr-only" role="status">
          {!busy && result.sent}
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
