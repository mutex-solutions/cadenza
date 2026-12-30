/** "They will see you as @mai.tran Change", before the button that makes the name live. Nothing once it is. */
import { useEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import type { NameLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { breakAtDots } from "./breakAtDots.tsx";
import { NameInput } from "./NameInput.tsx";
import "./names.css";

export function SeenAs({
  line,
  kind,
  retry,
  onRead,
  host,
  here,
}: {
  line: NameLine;
  kind: keyof typeof S.names.seen;
  /** The source it goes through, when that is another one. */
  host?: string;
  /** Share has room for trying the sender read again, without submitting the form. */
  retry?: (again: () => void) => ReactNode;
  /** Even an empty line can be the final answer. */
  onRead?: (host: string) => void;
  /** The server the name is on, when the line says so. */
  here?: string;
}) {
  const s = useSyncExternalStore(line.subscribe, line.getState);
  const [attempt, setAttempt] = useState(0);
  const [missed, setMissed] = useState<typeof s>();
  useEffect(() => {
    const loading = line.load(host);
    if (!retry) return;
    // Every answer, even an older server's 404, publishes a snapshot. A failed read leaves this one in place.
    const before = line.getState();
    let live = true;
    void loading.then(() => {
      if (!live) return;
      if (line.getState() === before) setMissed(before);
      else if (host) onRead?.(host);
    });
    return () => {
      live = false;
    };
  }, [line, host, retry, attempt, onRead]);
  if (retry && s === missed && !s.name && !s.look) return retry(() => setAttempt((n) => n + 1));
  if (!s.name && !s.look) return null;
  const server = s.server || here;
  return (
    <div className="seen-as">
      {s.name && !s.open && (
        <p>
          {S.names.seen[kind]}{" "}
          <span className="seen-name">
            <b>{breakAtDots(`@${s.name}`)}</b>
          </span>
          {server && ` on ${server}`}{" "}
          <button type="button" className="linkbtn" aria-label={`${S.names.change} your @name`} onClick={() => line.change()}>
            {S.names.change}
          </button>
        </p>
      )}
      {s.open && (
        <NameInput
          label={S.names.seen[kind]}
          state={s}
          hint={s.typed ? s.server && S.names.on(s.typed.replace(/^@/, ""), s.server) : s.asks && !s.look && S.names.choose(s.server)}
          focus={!s.asks}
          onType={(t) => line.type(t)}
          onPick={(n) => line.pick(n)}
        />
      )}
      {s.look && (
        <p className="seen-look" role="alert">
          {s.look}
        </p>
      )}
    </div>
  );
}
