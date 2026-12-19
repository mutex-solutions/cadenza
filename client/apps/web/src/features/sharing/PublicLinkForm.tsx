/** Share → Public link: publish a frozen copy of the version you see to a share host. */
import { useState, type FormEvent } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";

export function PublicLinkForm({
  id,
  hosts,
  version,
  latest,
  onDone,
}: {
  id: string;
  hosts: ShareHost[];
  /** The round on screen to freeze; omitted means the latest. */
  version?: number;
  /** The number of published versions; Keep in sync only applies to the latest. */
  latest?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const usable = hosts.filter((h) => h.publishes);
  // Hosts load after the first render: until you pick one, it is the first.
  const [picked, setHostId] = useState("");
  const hostId = picked || usable[0]?.id || "";
  const [wantsSync, setWantsSync] = useState(syncNewCopiesPref.get());
  const older = version !== undefined && latest !== undefined && version < latest;
  const sync = wantsSync && !older;
  const publish = useAction(async () => {
    await client.call("copy-publish", { params: { id }, body: { host_id: hostId, sync, version } });
    onDone();
  });
  if (usable.length === 0) return <p className="cz-hint">Add a share host in Settings → Sources to make public links.</p>;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void publish.run();
  };
  return (
    <form className="cz-dest" onSubmit={submit}>
      <div className="cz-dest-h">
        <b>Public link</b>
        <small>Anyone with the link can read a frozen copy. Changes here don't reach it until you update it.</small>
      </div>
      <label>
        Share host{" "}
        <select className="select" value={hostId} onChange={(e) => setHostId(e.target.value)}>
          {usable.map((h) => (
            <option key={h.id} value={h.id}>
              {h.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        <input type="checkbox" checked={sync} disabled={older} onChange={(e) => setWantsSync(e.target.checked)} /> Keep in sync
      </label>
      <button type="submit" className="cz-btn primary" disabled={publish.busy || !hostId}>
        Publish a copy
      </button>
      <ErrorText error={publish.error} />
    </form>
  );
}
