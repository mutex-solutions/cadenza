/** Share → Send to a person: by @handle or email, then the copies people have. Via shows only with a choice. */
import { useState, type FormEvent } from "react";
import { personCopies, recipientError, sendVia, viaChoice, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, Select, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";

export function SendSection({
  id,
  here,
  hosts,
  copies,
  version,
  onDone,
}: {
  id: string;
  here: ShareSource;
  hosts: ShareHost[];
  copies: SentCopy[];
  /** The version on screen to freeze; omitted means the latest. */
  version?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const [issue, setIssue] = useState("");
  const [presses, setPresses] = useState(0);
  const [to, setTo] = useState("");
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const send = useAction(async () => {
    await client.call("copy-send", { params: { id }, body: { to: to.trim(), host_id: hostId || undefined, version } });
    setTo("");
    onDone();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const problem = recipientError(to);
    setIssue(problem);
    setPresses((n) => n + 1);
    if (!problem) void send.run();
  };
  return (
    <section className="share-sec" aria-labelledby="share-send">
      <h3 id="share-send" className="share-lbl">
        Send to a person
      </h3>
      <form className="cz-dest" onSubmit={submit}>
        <div className="cz-send-row">
          <input
            className="field"
            value={to}
            onChange={(e) => {
              setIssue("");
              send.setError(null);
              setTo(e.target.value);
            }}
            placeholder="@handle or email"
            aria-label="Email or @handle"
          />
          <button type="submit" className="btn pri" disabled={send.busy || !to.trim()}>
            Send
          </button>
        </div>
        <p className="share-line">
          <small>They get a read-only copy. Someone new gets a request first.</small>
        </p>
        {pick && <Select label="Via" value={hostId} onChange={setHostId} options={via} />}
        {/* A new one for each press, so the same refusal comes into view again. */}
        <ErrorText key={presses} error={issue || send.error} />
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
