import { timeAgo } from "@cadenza/app-state";
import { goneIsDone } from "@cadenza/app-transport";
import type { Device } from "@cadenza/app-transport/api";
import { useState } from "react";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { disablePush } from "./push.ts";
import type { Say } from "./Notice.tsx";

const PROVIDERS: Record<string, string> = { webpush: "Browser", expo: "Android app" };

/** One phone or browser that gets notifications, with Remove. */
export function DeviceRow({ device: d, mine, onRemoved, say }: { device: Device; mine: boolean; onRemoved: () => void; say: Say }) {
  const { client } = useServices();
  const name = d.name || d.provider;
  const [confirm, setConfirm] = useState(false);
  const remove = async () => {
    if (mine) await disablePush(client);
    else await goneIsDone(client.call("device-remove", { params: { id: d.id } }));
    say(`${name} no longer gets notifications`);
    onRemoved();
  };
  const delivered = d.last_ok_at ? `last delivered ${timeAgo(d.last_ok_at)}` : "nothing delivered yet";
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">
          {name}
          {mine ? " (this browser)" : ""}
        </span>
        <small>
          {PROVIDERS[d.provider] ?? d.provider} · {delivered}
        </small>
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
