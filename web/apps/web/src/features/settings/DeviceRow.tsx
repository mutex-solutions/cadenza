import { timeAgo } from "@cadenza/app-state";
import type { Device } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { disablePush } from "../../lib/push.ts";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";

const PROVIDERS: Record<string, string> = { webpush: "Browser", expo: "Android app" };

/** One phone or browser that gets notifications, with Remove. */
export function DeviceRow({ device: d, mine, onRemoved, say }: { device: Device; mine: boolean; onRemoved: () => void; say: Say }) {
  const { client } = useServices();
  const name = d.name || d.provider;
  const remove = useAction(async () => {
    if (mine) await disablePush(client);
    else await client.call("device-remove", { params: { id: d.id } });
    say(`${name} no longer gets notifications`);
    onRemoved();
  });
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
        <ErrorText error={remove.error} />
      </span>
      <button type="button" className="set-link bad" disabled={remove.busy} onClick={() => void remove.run()} aria-label={`Remove ${name}`}>
        Remove
      </button>
    </li>
  );
}
