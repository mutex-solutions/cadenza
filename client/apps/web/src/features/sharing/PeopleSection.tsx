/** Settings → People: your @name (a handle on a server before v0.3.8), who can send to you, the always-accept list, who you sent to, and the blocked list. */
import { useCallback, useEffect, useState } from "react";
import { addressOf, knowsNames, NAME_RULE, personLabel, validEmail, validHandle, wasLine } from "@cadenza/app-state";
import type { PeopleSettings, Person } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { composing, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { OwnName } from "../names/OwnName.tsx";
import { MentionSetting } from "./MentionSetting.tsx";
import { PersonDialog } from "./PersonDialog.tsx";

const SENDERS: [value: string, label: string][] = [
  ["approve", "Anyone, after you accept"],
  ["contacts", "Only people you always accept"],
  ["nobody", "Nobody"],
];

export function PeopleSection() {
  const { client, source } = useServices();
  const [people, setPeople] = useState<PeopleSettings | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [handle, setHandle] = useState("");
  const [invalid, setInvalid] = useState(false);
  const [saved, setSaved] = useState(false);
  const [open, setOpen] = useState<Person | null>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("people").then(
      (p) => {
        setPeople(p);
        setHandle(p.handle);
      },
      (e: unknown) => setLoadError(e),
    );
  }, [client]);
  useEffect(load, [load]);
  const save = useAction(async (body: { handle?: string; who_can_send?: string }) => {
    setPeople(await client.call("people-set", { body }));
    if (body.handle) setSaved(true);
  });
  const change = useAction(async (f: () => Promise<unknown>) => {
    await f();
    load();
  });
  if (!people) {
    return loadError ? (
      <section className="set-section" aria-labelledby="set-people">
        <h2 id="set-people" className="set-lbl">
          People
        </h2>
        <ErrorText error={loadError} onRetry={load} />
      </section>
    ) : null;
  }
  // Missing from a server before 0.3.1.
  const sentTo = (people.sent_to as Person[] | undefined) ?? [];
  return (
    <section className="set-section" aria-labelledby="set-people">
      <h2 id="set-people" className="set-lbl">
        People
      </h2>
      <p className="set-note set-before">{S.people.share}</p>
      <ul className="set-cells">
        {knowsNames(people) && <OwnName people={people} server={addressOf(source?.url ?? location.origin)} onChanged={setPeople} />}
        {!knowsNames(people) && (
          <li className="set-cell set-request">
            <label className="set-tx" htmlFor="people-handle">
              Your handle<small>{S.people.handleHint(people.handle)}</small>
              {invalid && <small role="alert">{validEmail(handle) ? `${S.people.handleIsEmail} ${S.people.share}` : NAME_RULE}</small>}
              {saved && <small role="status">Handle saved</small>}
            </label>
            <input
              id="people-handle"
              className="field set-inline"
              value={handle}
              disabled={save.busy}
              aria-invalid={invalid}
              onChange={(e) => {
                setHandle(e.target.value);
                setInvalid(false);
                setSaved(false);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !composing(e.nativeEvent)) e.currentTarget.blur();
              }}
              onBlur={() => {
                if (handle === people.handle) return;
                if (!validHandle(handle)) setInvalid(true);
                else void save.run({ handle });
              }}
            />
          </li>
        )}
        <li className="set-cell set-request share-senders">
          <label className="set-tx" id="senders-label" htmlFor="people-senders">
            Who can send to you
          </label>
          <select
            id="people-senders"
            className="select set-inline"
            value={people.who_can_send}
            onChange={(e) => void save.run({ who_can_send: e.target.value })}
          >
            {SENDERS.map(([v, l]) => (
              <option key={v} value={v}>
                {l}
              </option>
            ))}
          </select>
          <div role="radiogroup" aria-labelledby="senders-label">
            {SENDERS.map(([value, label]) => (
              <label key={value}>
                <input
                  type="radio"
                  name="senders"
                  value={value}
                  checked={people.who_can_send === value}
                  disabled={save.busy}
                  onChange={() => void save.run({ who_can_send: value })}
                />
                {label}
              </label>
            ))}
          </div>
        </li>
      </ul>
      <MentionSetting />
      <h2 className="set-lbl">Always accept</h2>
      <ul className="set-cells">
        {people.contacts.map((p) => (
          <li key={p.id} className="set-cell">
            <button type="button" className="set-tx set-open" onClick={() => setOpen(p)}>
              {personLabel(p)}
              {wasLine(p) && <small>{wasLine(p)}</small>}
            </button>
            <button
              type="button"
              className="set-link"
              onClick={() => void change.run(() => client.call("person-always-remove", { params: { id: p.id } }))}
            >
              Ask first
            </button>
          </li>
        ))}
        {people.contacts.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>No one yet. Choose “Always accept” on a share request.</small>
            </span>
          </li>
        )}
      </ul>
      {sentTo.length > 0 && (
        <>
          <h2 className="set-lbl">You sent to</h2>
          <ul className="set-cells">
            {sentTo.map((p) => (
              <li key={p.id} className="set-cell">
                <button type="button" className="set-tx set-open" onClick={() => setOpen(p)}>
                  {personLabel(p)}
                  {wasLine(p) && <small>{wasLine(p)}</small>}
                  <small>See what you sent, or take it back</small>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {people.blocked.length > 0 && (
        <>
          <h2 className="set-lbl">Blocked</h2>
          <ul className="set-cells">
            {people.blocked.map((p) => (
              <li key={p.id} className="set-cell">
                <span className="set-tx">{personLabel(p)}</span>
                <button
                  type="button"
                  className="set-link"
                  onClick={() => void change.run(() => client.call("person-unblock", { params: { id: p.id } }))}
                >
                  Unblock
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <ErrorText error={save.error ?? change.error} />
      {open && <PersonDialog person={open} onClose={() => setOpen(null)} onChanged={load} />}
    </section>
  );
}
