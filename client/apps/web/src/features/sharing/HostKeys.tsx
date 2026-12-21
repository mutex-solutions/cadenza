/** Sources that publish here, each connected by code and named by you; disconnecting stops it at once and its copies stay. */
import { useCallback, useEffect, useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { HostKeyRow } from "./HostKeyRow.tsx";

export function HostKeys({ name }: { name: string }) {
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
  if (keys.length === 0 && !loadError) return null;
  return (
    <section className="set-section" aria-labelledby="set-host-keys">
      <h2 id="set-host-keys" className="set-lbl">
        Sources that publish here
      </h2>
      <p className="set-note set-before">
        These sources were connected by code and publish public copies to your account on {name}. Name each so you know which is which.
      </p>
      <ul className="set-cells">
        {keys.map((k) => (
          <HostKeyRow key={k.id} hostKey={k} onChanged={load} />
        ))}
      </ul>
      <ErrorText error={loadError} onRetry={load} />
    </section>
  );
}
