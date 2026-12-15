/** One share host in Settings → Sources: rename it, its two switches, and Remove. */
import { useState } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function HostRow({ host, onChanged }: { host: ShareHost; onChanged: () => void }) {
  const { client } = useServices();
  const [name, setName] = useState(host.name);
  const set = useAction(async (body: { name?: string; agents_may_publish?: boolean; publishes?: boolean }) => {
    await client.call("share-host-set", { params: { id: host.id }, body });
    onChanged();
  });
  const remove = useAction(async () => {
    await client.call("share-host-remove", { params: { id: host.id } });
    onChanged();
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <input
          className="cz-field"
          aria-label={`Name of ${host.url}`}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onBlur={() => name.trim() && name !== host.name && void set.run({ name })}
        />
        <small>
          {host.url} · {host.copies.length} {host.copies.length === 1 ? "copy" : "copies"}
        </small>
      </span>
      <label>
        <input type="checkbox" checked={host.publishes} onChange={(e) => void set.run({ publishes: e.target.checked })} /> This server
        publishes copies here
      </label>
      <label>
        <input type="checkbox" checked={host.agents_may_publish} onChange={(e) => void set.run({ agents_may_publish: e.target.checked })} />{" "}
        Agents may publish here
      </label>
      <button type="button" className="cz-btn danger" disabled={remove.busy} onClick={() => void remove.run()}>
        Remove
      </button>
      <ErrorText error={set.error ?? remove.error} />
    </li>
  );
}
