/**
 * One person (the mock's personSheet): what you sent them, each with Remove,
 * and Remove from all; what they sent you; Always accept; Block. Uses the same
 * endpoints as the phone (person, copy-remove, person-take-back).
 */
import { useCallback, useEffect, useState } from "react";
import { copyWhere } from "@cadenza/app-state";
import type { Person, PersonPage } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, SwitchRow } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function PersonDialog({ person: p, onClose, onChanged }: { person: Person; onClose: () => void; onChanged: () => void }) {
  const { client, toaster } = useServices();
  const [page, setPage] = useState<PersonPage | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    client.call("person", { params: { id: p.id } }).then(setPage, setError);
  }, [client, p.id]);
  useEffect(load, [load]);
  const act = async (f: () => Promise<unknown>, done: string, close = false) => {
    setError(null);
    try {
      await f();
      toaster.show(done);
      onChanged();
      if (close) onClose();
      else load();
    } catch (e) {
      setError(e);
    }
  };
  const name = p.name || p.handle;
  const first = name.split(" ")[0] ?? name;
  const sent = (page?.sent ?? []).filter((c) => c.state !== "removed");
  return (
    <Dialog title={name} onClose={onClose}>
      <p className="set-hint mono">
        @{p.handle} · {p.server}
      </p>
      <h3 className="set-lbl">You sent {first}</h3>
      <ul className="set-cells">
        {sent.map((c) => (
          <li key={c.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{c.title}</span>
              <small>{copyWhere(c)}</small>
            </span>
            <Button
              variant="link-danger"
              aria-label={`Take back ${c.title}`}
              onClick={() =>
                void act(
                  () => client.call("copy-remove", { params: { id: c.id } }),
                  `${first} can't open “${c.title}” any more. They may have seen it`,
                )
              }
            >
              Remove
            </Button>
          </li>
        ))}
        {sent.length > 1 && (
          <li className="set-cell">
            <Button
              variant="link-danger"
              onClick={() =>
                void act(() => client.call("person-take-back", { params: { id: p.id } }), `Took back ${sent.length} from ${first}`)
              }
            >
              Remove from all {sent.length}
            </Button>
          </li>
        )}
        {page && sent.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>Nothing.</small>
            </span>
          </li>
        )}
      </ul>
      <h3 className="set-lbl">{first} sent you</h3>
      <ul className="set-cells">
        {(page?.received ?? []).map((x) => (
          <li key={x.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{x.title || "A shared artifact"}</span>
              <small>{x.state === "request" || x.state === "pending" ? "Waiting for your OK" : x.state}</small>
            </span>
          </li>
        ))}
        {page && page.received.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>Nothing.</small>
            </span>
          </li>
        )}
      </ul>
      <div className="cell-g">
        <SwitchRow
          label="Always accept"
          hint="Off: each share waits for your OK."
          on={!!page?.always}
          disabled={!page}
          onToggle={() =>
            void act(
              () => client.call(page?.always ? "person-always-remove" : "person-always", { params: { id: p.id } }),
              page?.always ? `${first}'s next share will ask first` : `${first} can share with you directly`,
            )
          }
        />
      </div>
      <Button
        variant="link-danger"
        onClick={() =>
          void act(() => client.call("person-block", { params: { id: p.id } }), `Blocked ${first}. What they sent you is removed`, true)
        }
      >
        Block {first}
      </Button>
      <ErrorText error={error} />
      <p className="set-hint">Removing takes it back from now on. They may have seen it already.</p>
    </Dialog>
  );
}
