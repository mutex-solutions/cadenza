import { useCallback, useEffect, useState } from "react";
import { deviceSubtitle } from "@cadenza/app-state";
import type { SigninDevice } from "@cadenza/app-transport/api";
import { Confirm, Dialog, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ApproveDevice } from "./ApproveDevice.tsx";
import { SecurityEntries } from "./SecurityEntries.tsx";

/** How many signed-in devices show before "Show N more". */
const SHOWN = 6;

/** Settings → Signed-in devices: sign-out, approving a new one by its code, and the security log. */
export function DevicesPanel() {
  const { client } = useServices();
  const [list, setList] = useState<SigninDevice[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState("");
  const [log, setLog] = useState(false);
  const [all, setAll] = useState(false);
  const [approving, setApproving] = useState(false);
  const load = useCallback(() => {
    setError(null);
    client.call("signin-devices").then(
      (r) => setList(r.devices),
      (e: unknown) => {
        setList(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  const end = useAction(async (d: SigninDevice) => {
    await client.call("signin-device-end", { params: { id: d.id } });
    setDone(`Signed out ${d.name}`);
    load();
  });
  const [confirm, setConfirm] = useState(false);
  const endOthers = async () => {
    await client.call("signin-devices-end-others");
    setDone("Signed out everywhere else");
    load();
  };
  const others = (list ?? []).filter((d) => !d.current).length;
  // A device approved by code can't sign the others out: the server refuses it.
  const byCode = !!(list ?? []).find((d) => d.current)?.approved_by;
  // This device first, then the most recent few; a long tail stays folded.
  const sorted = [...(list ?? [])].sort((a, b) => Number(!!b.current) - Number(!!a.current));
  const shown = all ? sorted : sorted.slice(0, SHOWN);
  return (
    <section className="set-section" aria-labelledby="devices-title">
      <h2 id="devices-title" className="set-lbl">
        Clients: phones and browsers signed in
      </h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      <ul className="set-cells" aria-label="Phones and browsers signed in">
        {shown.map((d) => (
          <li key={d.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{d.name}</span>
              <small>{deviceSubtitle(d, Date.now(), sorted)}</small>
            </span>
            {d.current ? (
              <small className="mono">this one</small>
            ) : (
              <button type="button" className="set-link bad" onClick={() => void end.run(d)} aria-label={`Sign out ${d.name}`}>
                Sign out
              </button>
            )}
          </li>
        ))}
        {!all && sorted.length > SHOWN && (
          <li>
            <button type="button" className="set-cell set-more" onClick={() => setAll(true)}>
              Show {sorted.length - SHOWN} more
            </button>
          </li>
        )}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setApproving(true)}>
            <Icon name="plus" size={18} />
            Approve a phone or browser
          </button>
        </li>
        {others > 0 && !byCode && (
          <li>
            <button type="button" className="set-cell set-danger" onClick={() => setConfirm(true)}>
              Sign out everywhere else
            </button>
          </li>
        )}
      </ul>
      {done && (
        <p className="set-note" role="status">
          {done}
        </p>
      )}
      <ErrorText error={end.error} />
      {confirm && (
        <Confirm danger title="Sign out everywhere else?" confirmLabel="Sign out" onConfirm={endOthers} onClose={() => setConfirm(false)}>
          Only this browser will stay signed in.
        </Confirm>
      )}
      <ul className="set-cells set-after-note">
        <li>
          <button type="button" className="set-cell" onClick={() => setLog(true)}>
            <span className="set-tx">
              Security log
              <small>Sign-ins, failures, invites and setting changes.</small>
            </span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </button>
        </li>
      </ul>
      {approving && (
        <ApproveDevice
          onClose={() => setApproving(false)}
          onDone={(message) => {
            setApproving(false);
            setDone(message);
            load();
          }}
        />
      )}
      {log && (
        <Dialog title="Security log" onClose={() => setLog(false)}>
          <SecurityEntries />
        </Dialog>
      )}
    </section>
  );
}
