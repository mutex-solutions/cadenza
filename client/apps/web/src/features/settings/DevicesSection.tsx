import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { TrustedDevice } from "@cadenza/app-transport/api";
import { ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { trustedDevicePref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ConnectDevice } from "./ConnectDevice.tsx";
import type { Say } from "./Notice.tsx";
import { PendingDeviceRow } from "./PendingDeviceRow.tsx";
import { usePendingDevices } from "./usePendingDevices.ts";

/**
 * Settings → Clients (Local mode): devices waiting to connect with their
 * codes, this browser, the phones and browsers approved on this server with
 * Remove, and Connect a phone or browser. Public mode signs people in
 * instead, so the section is hidden there.
 */
export function DevicesSection({ say }: { say: Say }) {
  const { client } = useServices();
  const mine = trustedDevicePref.use();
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
  useEffect(load, [load]);
  const requests = usePendingDevices((message) => {
    setConnecting(false);
    say(message);
    load();
  });
  const listed = !!devices?.some((d) => d.id === mine);
  return (
    <section className="set-section" aria-labelledby="set-devices">
      <h3 id="set-devices" className="set-lbl">
        Phones and browsers
      </h3>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && devices === null && <p className="set-hint">Loading…</p>}
      <ul className="set-cells">
        {requests.pending.map((p) => (
          <PendingDeviceRow key={p.id} request={p} actions={requests} />
        ))}
        {devices !== null && (mine ? !listed : devices.length === 0) && (
          <li className="set-cell">
            <span className="set-tx">
              <span className="set-ink">This browser</span>
              <small>Signed in now</small>
            </span>
          </li>
        )}
        {devices?.map((d) => (
          <TrustedRow key={d.id} device={d} mine={d.id === mine} onRemoved={load} say={say} />
        ))}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setConnecting(true)}>
            <Icon name="plus" size={18} />
            Connect a phone or browser
          </button>
        </li>
      </ul>
      {!connecting && <ErrorText error={requests.error} />}
      <p className="set-note">Local mode has no accounts. Each new device is approved once from one you already trust.</p>
      {connecting && (
        <ConnectDevice
          actions={requests}
          onClose={() => {
            requests.clearError();
            setConnecting(false);
          }}
        />
      )}
    </section>
  );
}

/** One approved phone or browser, with Remove (it is signed out); this browser's own row says so. */
function TrustedRow({ device: d, mine, onRemoved, say }: { device: TrustedDevice; mine: boolean; onRemoved: () => void; say: Say }) {
  const { client } = useServices();
  const remove = useAction(async () => {
    await client.call("trusted-device-remove", { params: { id: d.id } });
    say(`Removed ${d.name}. It's signed out`);
    onRemoved();
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{mine ? "This browser" : d.name}</span>
        <small>
          {mine && `${d.name} · `}Approved {timeAgo(d.created_at)} · last seen {timeAgo(d.last_seen_at)}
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
