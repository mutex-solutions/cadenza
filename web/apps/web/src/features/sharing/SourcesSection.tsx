/**
 * Settings → Sources: the share hosts this server publishes copies to
 * (R25, R96), each with its switches, whether new public copies keep in
 * sync (kept on this device), and the keys other servers use here.
 */
import { useCallback, useEffect, useState } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, Switch } from "@cadenza/ui-web";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { AddHostForm } from "./AddHostForm.tsx";
import { HostKeys } from "./HostKeys.tsx";
import { HostRow } from "./HostRow.tsx";

export function SourcesSection() {
  const { client } = useServices();
  const [hosts, setHosts] = useState<ShareHost[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const syncNew = syncNewCopiesPref.use();
  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    client.call("share-hosts").then(
      (r) => {
        setHosts(r.hosts);
        setLoading(false);
      },
      (e: unknown) => {
        setLoading(false);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  return (
    <>
      <section className="set-section" aria-labelledby="set-sources">
        <h2 id="set-sources" className="set-lbl">
          Sources
        </h2>
        {loading && hosts === null && !error ? <p className="set-hint">Loading…</p> : null}
        <ul className="set-cells">
          {hosts?.map((h) => (
            <HostRow key={h.id} host={h} onChanged={load} />
          ))}
        </ul>
        <AddHostForm onAdded={load} />
        <div className="set-cell">
          <span className="set-tx">
            Keep new public copies in sync
            <small>Off: a copy changes only when you press Update. You can change it for each artifact in Share.</small>
          </span>
          <Switch on={syncNew} label="Keep new public copies in sync" onToggle={() => syncNewCopiesPref.set(!syncNew)} />
        </div>
        <ErrorText error={error} onRetry={load} />
      </section>
      <HostKeys />
    </>
  );
}
