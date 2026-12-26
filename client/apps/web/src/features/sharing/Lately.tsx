/** Under the people field: those on this server you gave something to before. Strangers are never offered. */
import { useEffect, useState, useSyncExternalStore, type RefObject } from "react";
import { latelyGivenTo, type PeopleList } from "@cadenza/app-state";
import type { Person } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

export function Lately({ people, input }: { people: PeopleList; input: RefObject<HTMLInputElement | null> }) {
  const { client } = useServices();
  const { boxes, busy } = useSyncExternalStore(people.subscribe, people.getState);
  const [known, setKnown] = useState<Person[]>([]);
  useEffect(() => {
    let live = true;
    // Only a help: without it the field takes everybody all the same.
    client.call("people").then(
      (p) => live && setKnown(latelyGivenTo(p)),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  const left = known.filter((p) => !boxes.some((b) => b.name.toLowerCase() === `@${p.handle}`.toLowerCase()));
  if (!left.length) return null;
  return (
    <div className="share-lately" role="group" aria-label="People you sent to before">
      <span aria-hidden="true">Lately:</span>
      {left.map((p) => (
        <button
          key={p.id}
          type="button"
          className="btn sm"
          disabled={busy}
          aria-label={`Add @${p.handle}`}
          onClick={() => {
            people.put(`@${p.handle}`);
            input.current?.focus();
          }}
        >
          {p.name || `@${p.handle}`}
        </button>
      ))}
    </div>
  );
}
