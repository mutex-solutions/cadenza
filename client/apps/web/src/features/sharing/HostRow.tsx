/** One share host in Settings → Sources: rename it, its two switches, and Remove. */
import { useState } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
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
    <li className="set-host">
      <div className="set-cell">
        <span className="set-tx">
          <input
            className="field set-name"
            aria-label={`Name of ${host.url}`}
            value={name}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => name.trim() && name !== host.name && void set.run({ name })}
          />
          <small className="mono">
            {host.url} · {host.copies.length} {host.copies.length === 1 ? "copy" : "copies"}
          </small>
        </span>
        <button type="button" className="set-link bad" disabled={remove.busy} onClick={() => void remove.run()}>
          Remove
        </button>
      </div>
      <SwitchRow
        label="This server publishes copies here"
        switchLabel={`This server publishes copies to ${host.name || host.url}`}
        on={host.publishes}
        disabled={set.busy}
        onToggle={() => void set.run({ publishes: !host.publishes })}
      />
      <SwitchRow
        label="Agents may publish here"
        switchLabel={`Agents may publish to ${host.name || host.url}`}
        hint="Agents can publish what they made. Publishing yours always needs your OK first."
        on={host.agents_may_publish}
        disabled={set.busy}
        onToggle={() => void set.run({ agents_may_publish: !host.agents_may_publish })}
      />
      <ErrorText error={set.error ?? remove.error} />
    </li>
  );
}
