/** Settings → People (R63, R74): your handle, who can send to you, always-accept and blocked lists. */
import { useCallback, useEffect, useState } from "react";
import { personLabel } from "@cadenza/app-state";
import type { PeopleSettings, Person } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { PersonDialog } from "./PersonDialog.tsx";

const SENDERS: [value: string, label: string][] = [
  ["approve", "Anyone, after you accept"],
  ["contacts", "Only people you always accept"],
  ["nobody", "Nobody"],
];

export function PeopleSection() {
  const { client } = useServices();
  const [people, setPeople] = useState<PeopleSettings | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [handle, setHandle] = useState("");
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
  return (
    <section className="set-section" aria-labelledby="set-people">
      <h2 id="set-people" className="set-lbl">
        People
      </h2>
      <ul className="set-cells">
        <li className="set-cell set-request">
          <label className="set-tx" htmlFor="people-handle">
            Your handle<small>People send to you as @{people.handle || "handle"}.</small>
          </label>
          <input
            id="people-handle"
            className="field set-inline"
            value={handle}
            onChange={(e) => setHandle(e.target.value)}
            onBlur={() => handle !== people.handle && void save.run({ handle })}
          />
        </li>
        <li className="set-cell set-request">
          <label className="set-tx" htmlFor="people-senders">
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
        </li>
      </ul>
      <h3 className="set-lbl">Always accept</h3>
      <ul className="set-cells">
        {people.contacts.map((p) => (
          <li key={p.id} className="set-cell">
            <button type="button" className="set-tx set-open" onClick={() => setOpen(p)}>
              {personLabel(p)}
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
      {people.blocked.length > 0 && (
        <>
          <h3 className="set-lbl">Blocked</h3>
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
