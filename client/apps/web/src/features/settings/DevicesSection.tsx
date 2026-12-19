import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { TrustedDevice } from "@cadenza/app-transport/api";
import { ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ConnectDevice } from "./ConnectDevice.tsx";
import type { Say } from "./Notice.tsx";

/**
 * Settings → Your devices (Local mode, R67): the phones and browsers approved
 * on this server, Remove, and Connect a phone or browser. Public mode signs
 * people in instead, so the section is hidden there.
 */
export function DevicesSection({ say }: { say: Say }) {
  const { client } = useServices();
  const [local, setLocal] = useState(false);
  const [devices, setDevices] = useState<TrustedDevice[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [connecting, setConnecting] = useState(false);
  const load = useCallback(() => {
    setError(null);
    client.call("trusted-devices").then(
      (r) => setDevices(r.devices),
      (e: unknown) => {
        setDevices(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(() => {
    client.call("version").then(
      (v) => {
        if (v.mode !== "local") return;
        setLocal(true);
        load();
      },
      () => undefined,
    );
  }, [client, load]);
  if (!local) return null;
  return (
    <section className="set-section" aria-labelledby="set-devices">
      <h2 id="set-devices" className="set-lbl">
        Your devices
      </h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && devices === null && <p className="set-hint">Loading…</p>}
      <ul className="set-cells">
        {devices?.map((d) => (
          <TrustedRow key={d.id} device={d} onRemoved={load} say={say} />
        ))}
        {!error && devices?.length === 0 && (
          <li className="set-cell">
            <small>No devices yet.</small>
          </li>
        )}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setConnecting(true)}>
            <Icon name="plus" size={18} />
            Connect a phone or browser
          </button>
        </li>
      </ul>
      <p className="set-note">Local mode has no accounts. Each new device is approved once from one you already trust.</p>
      {connecting && (
        <ConnectDevice
          onClose={() => setConnecting(false)}
          onDone={(message) => {
            setConnecting(false);
            say(message);
            load();
          }}
        />
      )}
    </section>
  );
}

/** One approved phone or browser, with Remove (it is signed out). */
function TrustedRow({ device: d, onRemoved, say }: { device: TrustedDevice; onRemoved: () => void; say: Say }) {
  const { client } = useServices();
  const remove = useAction(async () => {
    await client.call("trusted-device-remove", { params: { id: d.id } });
    say(`Removed ${d.name}. It's signed out`);
    onRemoved();
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{d.name}</span>
        <small>
          Approved {timeAgo(d.created_at)} · last seen {timeAgo(d.last_seen_at)}
        </small>
        <ErrorText error={remove.error} />
      </span>
      <button
        type="button"
        className="set-link bad"
        disabled={remove.busy}
        onClick={() => void remove.run()}
        aria-label={`Remove ${d.name}`}
      >
        Remove
      </button>
    </li>
  );
}
