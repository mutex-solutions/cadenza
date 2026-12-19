import { useCallback, useEffect, useState } from "react";
import { deviceSubtitle } from "@cadenza/app-state";
import type { SigninDevice } from "@cadenza/app-transport/api";
import { Dialog, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SecurityEntries } from "./SecurityEntries.tsx";

/** Settings → Signed-in devices, with sign-out and the security log (R53, R54). */
export function DevicesPanel() {
  const { client } = useServices();
  const [list, setList] = useState<SigninDevice[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState("");
  const [log, setLog] = useState(false);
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
  const endOthers = useAction(async () => {
    await client.call("signin-devices-end-others");
    setDone("Signed out everywhere else");
    load();
  });
  const others = (list ?? []).filter((d) => !d.current).length;
  return (
    <section className="set-section" aria-labelledby="devices-title">
      <h2 id="devices-title" className="set-lbl">
        Signed-in devices
      </h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      <ul className="set-cells" aria-label="Signed-in devices">
        {(list ?? []).map((d) => (
          <li key={d.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{d.name}</span>
              <small>{deviceSubtitle(d)}</small>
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
        {others > 0 && (
          <li>
            <button type="button" className="set-cell set-danger" onClick={() => void endOthers.run()} disabled={endOthers.busy}>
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
      <ErrorText error={end.error ?? endOthers.error} />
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
      {log && (
        <Dialog title="Security log" onClose={() => setLog(false)}>
          <SecurityEntries />
        </Dialog>
      )}
    </section>
  );
}
