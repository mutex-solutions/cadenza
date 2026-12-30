/** Settings → Sharing: the places this source publishes copies to, and the keys other sources use here. */
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { agentPublishing, whenServerSays } from "@cadenza/app-state";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, SwitchRow } from "@cadenza/ui-web";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { AgentLinks } from "./AgentLinks.tsx";
import { ConnectSourceForm } from "./ConnectSourceForm.tsx";
import { HostKeys } from "./HostKeys.tsx";
import { HostRow } from "./HostRow.tsx";

export function SourcesSection({
  children,
  name,
  hosted = true,
  publicMode = true,
}: {
  children?: ReactNode;
  /** This source, by its name. */
  name: string;
  hosted?: boolean;
  publicMode?: boolean;
}) {
  const { client } = useServices();
  const [hosts, setHosts] = useState<ShareHost[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [anything, setAnything] = useState(false);
  const syncNew = syncNewCopiesPref.use();
  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    void agentPublishing(client);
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
  useEffect(() => whenServerSays(client, "agent-publishing", setAnything), [client]);
  return (
    <>
      <section className="set-section" aria-labelledby="set-sources">
        <h2 id="set-sources" className="set-lbl">
          Sharing
        </h2>
        <p className="set-note set-before">Where public pages from {name} go. Each is a Public source you connected by code.</p>
        {children}
        {loading && hosts === null && !error ? <p className="set-hint">Loading…</p> : null}
        <ul className="set-cells">
          {hosts?.map((h) => (
            <HostRow key={h.id} host={h} here={name} anything={anything} onChanged={load} />
          ))}
          <ConnectSourceForm onConnected={load} here={name} hosted={hosted} />
        </ul>
        {anything && <AgentLinks hosts={hosts ?? undefined} onChanged={load} />}
        <h2 className="set-lbl">Public pages</h2>
        <div className="set-cells">
          <SwitchRow
            label="Keep new public pages up to date"
            hint="This browser only. Off: a page changes only when you press Update. You can change it for each artifact in Share."
            on={syncNew}
            onToggle={() => syncNewCopiesPref.set(!syncNew)}
          />
        </div>
        <p className="set-note">
          A public page shows the version you published and lives on the source you publish it to
          {publicMode ? "" : `, so ${name} stays private`}. Deleting something here never unpublishes its page there.
        </p>
        <ErrorText error={error} onRetry={load} />
      </section>
      {publicMode && <HostKeys />}
    </>
  );
}
