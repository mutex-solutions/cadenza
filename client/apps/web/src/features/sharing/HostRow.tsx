/** One place this source publishes copies to, in Settings → Sharing: rename it, its two switches, the copies on it, and Remove. This source itself is named, not renamed or removed. */
import { useState } from "react";
import { agentPublishWords, removeHostAsk } from "@cadenza/app-state";
import type { ShareHost } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { HostCopies } from "./HostCopies.tsx";
import { NameField } from "./NameField.tsx";

export function HostRow({
  host,
  here,
  anything,
  onChanged,
}: {
  host: ShareHost;
  /** This source, by its name. */ here: string;
  /** Agents publish whatever they can open, not only their own work. */ anything?: boolean;
  onChanged: () => void;
}) {
  const { client } = useServices();
  const set = useAction(async (body: { name?: string; agents_may_publish?: boolean; publishes?: boolean }) => {
    await client.call("share-host-set", { params: { id: host.id }, body });
    onChanged();
  });
  const [asking, setAsking] = useState(false);
  const name = host.here ? here : host.name || host.url;
  const ask = removeHostAsk(name, host.copies.length, here);
  const copies = `${host.copies.length} ${host.copies.length === 1 ? "copy" : "copies"}`;
  return (
    <li className="set-host">
      {host.here ? (
        <div className="set-cell">
          <span className="set-tx">
            {here}
            <small>
              Public pages can live on {here} itself · {copies}
            </small>
          </span>
        </div>
      ) : (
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
                {host.url} · {copies}
              </small>
            </NameField>
          </span>
          <button type="button" className="set-link bad" onClick={() => setAsking(true)}>
            Remove
          </button>
        </div>
      )}
      {host.disconnected ? (
        <p className="set-hint">
          {name} disconnected {here}, so nothing goes there any more. Connect it again, or remove it here.
        </p>
      ) : (
        <>
          <SwitchRow
            label={`${here} publishes copies here`}
            switchLabel={`${here} publishes copies to ${name}`}
            on={host.publishes}
            disabled={set.busy}
            onToggle={() => void set.run({ publishes: !host.publishes })}
          />
          <SwitchRow
            label="Agents may publish here"
            switchLabel={`Agents may publish to ${name}`}
            hint={anything ? agentPublishWords.switchHint : agentPublishWords.switchHintOwn}
            on={host.agents_may_publish}
            disabled={set.busy}
            onToggle={() => void set.run({ agents_may_publish: !host.agents_may_publish })}
          />
        </>
      )}
      <HostCopies copies={host.copies} name={name} disconnected={host.disconnected} onChanged={onChanged} />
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
