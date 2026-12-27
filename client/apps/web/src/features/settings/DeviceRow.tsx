import { agoText, deviceKind } from "@cadenza/app-state";
import { goneIsDone } from "@cadenza/app-transport";
import type { Device } from "@cadenza/app-transport/api";
import { useState } from "react";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { disablePush } from "./push.ts";
import type { Say } from "./Notice.tsx";

interface Props {
  device: Device;
  mine: boolean;
  /** Why the last notification to it failed, when nothing got through since. */
  failure?: string;
  onRemoved: () => void;
  say: Say;
}

/** One phone or browser that gets notifications, with Remove. */
export function DeviceRow({ device: d, mine, failure, onRemoved, say }: Props) {
  const { client } = useServices();
  const name = d.name || d.provider;
  const [confirm, setConfirm] = useState(false);
  const remove = async () => {
    if (mine) await disablePush(client);
    else await goneIsDone(client.call("device-remove", { params: { id: d.id } }));
    say(`${name} no longer gets notifications`);
    onRemoved();
  };
  const delivered = d.last_ok_at ? `last delivered ${agoText(d.last_ok_at)}` : "nothing delivered yet";
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">
          {name}
          {mine ? " (this browser)" : ""}
        </span>
        <small>
          {deviceKind(d.provider)} · {delivered}
        </small>
        {failure && <small className="set-warning">{failure}</small>}
      </span>
      <button type="button" className="set-link bad" onClick={() => setConfirm(true)} aria-label={`Remove ${name}`}>
        Remove
      </button>
      {confirm && (
        <Confirm danger title={`Remove ${name}?`} confirmLabel="Remove" onConfirm={remove} onClose={() => setConfirm(false)}>
          This device will stop getting notifications.
        </Confirm>
      )}
    </li>
  );
}
