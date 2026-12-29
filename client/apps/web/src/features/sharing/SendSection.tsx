/** Share → Send a copy, on an older server: one or several, by @name or email, then the copies people have. Via shows only with a choice. */
import { useRef, useState } from "react";
import {
  addressOf,
  personCopies,
  sendCopies,
  sendLabel,
  accountFirstLine,
  limitLine,
  nobodyToSend,
  sendVia,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { picturesStored } from "../../app/drawnPictures.ts";
import { HostSelect } from "./HostSelect.tsx";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";
import { PeopleField } from "./PeopleField.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";
import { useSendOffers } from "./useSendOffers.ts";
import { useSending } from "./useSending.ts";

export function SendSection({
  id,
  here,
  data,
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
  const { hosts, copies } = data;
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick, gone } = viaChoice(via, chosen);
  const sending = useSending(
    async (list, line) => (gone ? undefined : sendCopies(client, list, { id, hostId, chosen, version, line, first: picturesStored })),
    onDone,
    {
      at: hostId,
      name: via.find((v) => v.value === hostId)?.label ?? here.name,
      host: hostId,
      chosen,
    },
  );
  const { people, line, busy, nobody, press, sent, failed } = sending;
  const { offers, field, submit } = useSendOffers(sending, pick ? addressOf(here.url) : undefined);
  const input = useRef<HTMLInputElement>(null);
  const hint = accountFirstLine(people, hostId, data);
  return (
    <section className="share-sec" aria-labelledby="share-send">
      <h3 id="share-send" className="share-lbl">
        Send a copy
      </h3>
      {nobodyToSend(here, hosts) ? (
        <p className="dlg-hint">{S.shareOriginal.alone(here.name)}</p>
      ) : (
        <form className="cz-dest" onSubmit={(e) => void submit(e)}>
          {/* Before the button that makes the name live. */}
          <SeenAs line={line} kind="send" host={hostId} here={addressOf(here.url)} />
          <div className="cz-send-row">
            <PeopleField people={people} on={sending.on} label={S.names.recipient} input={input} offers={offers} />
            <button
              type="submit"
              className="btn pri"
              disabled={busy || nobody || gone}
              // The keyboard stays in the form when the button goes grey.
              onClick={(e) => !e.detail && input.current?.focus()}
            >
              {busy ? "Sending…" : sendLabel(people.count())}
            </button>
          </div>
          {offers.list}
          <p className="share-line" role="status">
            {limitLine(people, hostId, data.left)}
            {hint && <small>{hint}</small>}
          </p>
          {/* The open list may have a note of its own; one at a time. */}
          {!(offers.list && field === "known") && (
            <p className="share-line">
              <small>They get a read-only copy. Someone new gets a request first.</small>
            </p>
          )}
          {pick && <HostSelect label="Via" value={hostId} gone={gone} onChange={setHostId} options={via} disabled={busy} />}
          <span className="sr-only" role="status">
            {sent}
          </span>
          {/* A new one for each press, so the same refusal comes into view again. */}
          <ErrorText key={press} error={failed} />
        </form>
      )}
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
