import { useCallback, useEffect, useState } from "react";
import { deviceSubtitle } from "@cadenza/app-state";
import type { SigninDevice } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SecurityLogSheet } from "./SecurityLogSheet.tsx";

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
    <section className="panel" aria-labelledby="devices-title">
      <h2 id="devices-title">Signed-in devices</h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      <ul className="cell-g" aria-label="Signed-in devices">
        {(list ?? []).map((d) => (
          <li key={d.id} className="cell">
            <span className="tx">
              {d.name}
              <small>{deviceSubtitle(d)}</small>
            </span>
            {d.current ? (
              <small className="mono muted">this one</small>
            ) : (
              <button className="linkbtn danger" onClick={() => void end.run(d)} aria-label={`Sign out ${d.name}`}>
                Sign out
              </button>
            )}
          </li>
        ))}
      </ul>
      {others > 0 && (
        <button className="cell danger" onClick={() => void endOthers.run()} disabled={endOthers.busy}>
          Sign out everywhere else
        </button>
      )}
      <p className="small" role="status">
        {done}
      </p>
      <ErrorText error={end.error ?? endOthers.error} />
      <button className="cell" onClick={() => setLog(true)}>
        <span className="tx">
          Security log
          <small>Sign-ins, failures, invites and setting changes.</small>
        </span>
      </button>
      {log && <SecurityLogSheet onClose={() => setLog(false)} />}
    </section>
  );
}
