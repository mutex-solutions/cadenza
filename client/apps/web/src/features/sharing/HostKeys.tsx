/** Servers that publish here, each connected by code; disconnecting stops it at once and its copies stay. */
import { useCallback, useEffect, useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { Confirm, ErrorText } from "@cadenza/ui-web";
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
  const [asking, setAsking] = useState<HostKey | null>(null);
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
            <button type="button" className="set-link bad" onClick={() => setAsking(k)}>
              Disconnect
            </button>
          </li>
        ))}
      </ul>
      <ErrorText error={loadError} onRetry={load} />
      {asking && (
        <Confirm
          title={`Disconnect ${asking.label || "this server"}?`}
          confirmLabel="Disconnect"
          danger
          onConfirm={async () => {
            await client.call("host-key-remove", { params: { id: asking.id } });
            load();
          }}
          onClose={() => setAsking(null)}
        >
          It can't publish here any more. The copies it already made stay.
        </Confirm>
      )}
    </section>
  );
}
