/** One place this source publishes copies to, in Settings → Sharing: rename it, its two switches, and Remove. */
import { useState } from "react";
import { removeHostAsk } from "@cadenza/app-state";
import type { ShareHost } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { NameField } from "./NameField.tsx";

export function HostRow({
  host,
  here,
  onChanged,
}: {
  host: ShareHost;
  /** This source, by its name. */ here: string;
  onChanged: () => void;
}) {
  const { client } = useServices();
  const set = useAction(async (body: { name?: string; agents_may_publish?: boolean; publishes?: boolean }) => {
    await client.call("share-host-set", { params: { id: host.id }, body });
    onChanged();
  });
  const [asking, setAsking] = useState(false);
  const ask = removeHostAsk(host.name || host.url, host.copies.length, here);
  return (
    <li className="set-host">
      <div className="set-cell">
        <span className="set-tx">
          <NameField
            value={host.name}
            label={`Name of ${host.url}`}
            save={async (name) => {
              await client.call("share-host-set", { params: { id: host.id }, body: { name } });
              onChanged();
            }}
          >
            <small className="mono">
              {host.url} · {host.copies.length} {host.copies.length === 1 ? "copy" : "copies"}
            </small>
          </NameField>
        </span>
        <button type="button" className="set-link bad" onClick={() => setAsking(true)}>
          Remove
        </button>
      </div>
      <SwitchRow
        label={`${here} publishes copies here`}
        switchLabel={`${here} publishes copies to ${host.name || host.url}`}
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
      <ErrorText error={set.error} />
      {asking && (
        <Confirm
          title={ask.title}
          confirmLabel="Remove"
          danger
          onConfirm={async () => {
            await client.call("share-host-remove", { params: { id: host.id } });
            onChanged();
          }}
          onClose={() => setAsking(false)}
        >
          {ask.message}
        </Confirm>
      )}
    </li>
  );
}
