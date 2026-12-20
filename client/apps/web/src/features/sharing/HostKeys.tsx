/**
 * Servers that publish here: each connected by code (ConnectPage), with its
 * last use. Disconnecting stops it at once; the copies it made stay.
 */
import { useCallback, useEffect, useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function HostKeys() {
  const { client } = useServices();
  const [keys, setKeys] = useState<HostKey[]>([]);
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("host-keys").then(
      (r) => setKeys(r.keys),
      (e: unknown) => setLoadError(e),
    );
  }, [client]);
  useEffect(load, [load]);
  const stop = useAction(async (id: string) => {
    await client.call("host-key-remove", { params: { id } });
    load();
  });
  if (keys.length === 0 && !loadError) return null;
  return (
    <section className="set-section" aria-labelledby="set-host-keys">
      <h2 id="set-host-keys" className="set-lbl">
        Servers that publish here
      </h2>
      <p className="set-note set-before">These servers were connected by code and publish public copies to your account here.</p>
      <ul className="set-cells">
        {keys.map((k) => (
          <li key={k.id} className="set-cell">
            <span className="set-tx">{k.label || "A Cadenza server"}</span>
            <button type="button" className="set-link bad" disabled={stop.busy} onClick={() => void stop.run(k.id)}>
              Disconnect
            </button>
          </li>
        ))}
      </ul>
      <ErrorText error={loadError} onRetry={load} />
      <ErrorText error={stop.error} />
    </section>
  );
}
