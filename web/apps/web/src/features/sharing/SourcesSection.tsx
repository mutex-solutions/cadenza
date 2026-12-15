/**
 * Settings → Sources: the share hosts this server publishes copies to
 * (R25, R96), each with its switches, and the keys other servers use here.
 */
import { useCallback, useEffect, useState } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { AddHostForm } from "./AddHostForm.tsx";
import { HostKeys } from "./HostKeys.tsx";
import { HostRow } from "./HostRow.tsx";

export function SourcesSection() {
  const { client } = useServices();
  const [hosts, setHosts] = useState<ShareHost[]>([]);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    client.call("share-hosts").then((r) => setHosts(r.hosts), setError);
  }, [client]);
  useEffect(load, [load]);
  return (
    <>
      <section className="set-section" aria-labelledby="set-sources">
        <h2 id="set-sources" className="set-lbl">
          Sources
        </h2>
        <ul className="set-cells">
          {hosts.map((h) => (
            <HostRow key={h.id} host={h} onChanged={load} />
          ))}
        </ul>
        <AddHostForm onAdded={load} />
        <ErrorText error={error} />
      </section>
      <HostKeys />
    </>
  );
}
