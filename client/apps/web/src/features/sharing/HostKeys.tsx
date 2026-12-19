/**
 * Host keys: other servers publish copies to your account here with one
 * (ADR-0022). A new key is shown once; stopping one leaves its copies.
 */
import { useCallback, useEffect, useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function HostKeys() {
  const { client } = useServices();
  const [keys, setKeys] = useState<HostKey[]>([]);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [fresh, setFresh] = useState("");
  const load = useCallback(() => {
    setLoadError(null);
    client.call("host-keys").then(
      (r) => setKeys(r.keys),
      (e: unknown) => setLoadError(e),
    );
  }, [client]);
  useEffect(load, [load]);
  const make = useAction(async () => {
    setFresh((await client.call("host-key-add", { body: { label: "" } })).key);
    load();
  });
  const stop = useAction(async (id: string) => {
    await client.call("host-key-remove", { params: { id } });
    load();
  });
  return (
    <section className="set-section" aria-labelledby="set-host-keys">
      <h2 id="set-host-keys" className="set-lbl">
        Host keys
      </h2>
      {fresh && (
        <p className="set-box set-after-note" role="status">
          Copy this key now; it is shown once: <span className="mono">{fresh}</span>
        </p>
      )}
      <p className="set-note set-before">Other servers publish copies to your account here with a host key.</p>
      <ul className="set-cells">
        {keys.map((k) => (
          <li key={k.id} className="set-cell">
            <span className="set-tx">{k.label}</span>
            <button type="button" className="set-link bad" disabled={stop.busy} onClick={() => void stop.run(k.id)}>
              Stop
            </button>
          </li>
        ))}
        <li>
          <button type="button" className="set-cell set-add" disabled={make.busy} onClick={() => void make.run()}>
            <Icon name="plus" size={18} />
            Make a host key
          </button>
        </li>
      </ul>
      <ErrorText error={loadError} onRetry={load} />
      <ErrorText error={make.error ?? stop.error} />
    </section>
  );
}
