import { useCallback, useEffect, useState } from "react";
import { byClientKind, newestOnly, timeAgo } from "@cadenza/app-state";
import { goneIsDone } from "@cadenza/app-transport";
import type { TrustedDevice } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Confirm, ErrorText, Icon } from "@cadenza/ui-web";
import { trustedDevicePref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ConnectDevice } from "./ConnectDevice.tsx";
import type { Say } from "./Notice.tsx";
import { PendingDeviceRow } from "./PendingDeviceRow.tsx";
import { usePendingDevices } from "./usePendingDevices.ts";

/** How often, and for how long, the list is asked again for a device that was just approved. */
const APPROVED_POLL_MS = 2000;
const APPROVED_WAIT_MS = 60_000;

/** Settings → Devices (Local mode; Public mode signs people in): waiting devices, then approved Phones and Browsers. */
export function DevicesSection({ say }: { say: Say }) {
  const { client, onChange } = useServices();
  const mine = trustedDevicePref.use();
  const [devices, setDevices] = useState<TrustedDevice[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [connecting, setConnecting] = useState(false);
  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    setError(null);
    client.call("trusted-devices").then(
      (r) => newest() && setDevices(r.devices),
      (e: unknown) => {
        if (!newest()) return;
        setDevices(null);
        setError(e);
      },
    );
  }, [client, ask]);
  useEffect(() => {
    load();
    // Another tab or phone may approve or remove one too.
    return onChange((e) => {
      if (!e || e.kind === "device.changed") load();
    });
  }, [load, onChange]);
  // An approved device joins the list when it collects its approval, a moment later: ask again until it is there.
  const [awaited, setAwaited] = useState<string | null>(null);
  const arrived = !awaited || !!devices?.some((d) => d.id === awaited);
  useEffect(() => {
    if (arrived) return;
    const again = setInterval(load, APPROVED_POLL_MS);
    const stop = setTimeout(() => setAwaited(null), APPROVED_WAIT_MS);
    return () => {
      clearInterval(again);
      clearTimeout(stop);
    };
  }, [arrived, load]);
  const requests = usePendingDevices((message, approvedId) => {
    setConnecting(false);
    say(message);
    if (approvedId) setAwaited(approvedId);
    load();
  });
  const listed = !!devices?.some((d) => d.id === mine);
  const groups = byClientKind(devices ?? []);
  return (
    <div className="set-section">
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && devices === null && <p className="set-hint">Loading…</p>}
      {requests.pending.length > 0 && (
        <ul className="set-cells" aria-label="Waiting">
          {requests.pending.map((p) => (
            <PendingDeviceRow key={p.id} request={p} actions={requests} />
          ))}
        </ul>
      )}
      {devices !== null && (
        <>
          <h2 className="set-lbl">Phones</h2>
          <ul className="set-cells" aria-label="Phones">
            {groups.phone.map((d) => (
              <TrustedRow key={d.id} device={d} mine={d.id === mine} onRemoved={load} say={say} />
            ))}
            {groups.phone.length === 0 && (
              <li className="set-cell">
                <span className="set-tx">
                  <small>No phone yet.</small>
                </span>
              </li>
            )}
          </ul>
        </>
      )}
      <h2 className="set-lbl">Browsers</h2>
      <ul className="set-cells" aria-label="Browsers">
        {/* A browser signed in with the password is on no list: it still shows, whatever else is approved. */}
        {devices !== null && !listed && (
          <li className="set-cell">
            <span className="set-tx">
              <span className="set-ink">This browser</span>
              <small>Signed in now</small>
            </span>
          </li>
        )}
        {groups.browser.map((d) => (
          <TrustedRow key={d.id} device={d} mine={d.id === mine} onRemoved={load} say={say} />
        ))}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setConnecting(true)}>
            <Icon name="plus" size={18} />
            Approve device
          </button>
        </li>
      </ul>
      {!connecting && <ErrorText error={requests.error} />}
      {devices?.some((d) => d.end_refused) && <p className="set-note">{S.settings.removesOnlyOwn}</p>}
      <p className="set-note">Local mode has no accounts. Each new phone or browser is approved once from a client you already trust.</p>
      {connecting && (
        <ConnectDevice
          actions={requests}
          onClose={() => {
            requests.clearError();
            setConnecting(false);
          }}
        />
      )}
    </div>
  );
}

/** One approved phone or browser, with Remove (it is signed out, so it asks first); this browser's own row says so. */
function TrustedRow({ device: d, mine, onRemoved, say }: { device: TrustedDevice; mine: boolean; onRemoved: () => void; say: Say }) {
  const { client } = useServices();
  const [confirm, setConfirm] = useState(false);
  const remove = async () => {
    await goneIsDone(client.call("trusted-device-remove", { params: { id: d.id } }));
    say(`Removed ${d.name}. It's signed out`);
    onRemoved();
  };
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{mine ? "This browser" : d.name}</span>
        <small>
          {mine && `${d.name} · `}Approved {timeAgo(d.created_at)} · last seen {timeAgo(d.last_seen_at)}
        </small>
      </span>
      {!d.end_refused && (
        <button type="button" className="set-link bad" onClick={() => setConfirm(true)} aria-label={`Remove ${d.name}`}>
          Remove
        </button>
      )}
      {confirm && (
        <Confirm
          danger
          title={S.settings.removeDeviceQuestion(d.name)}
          confirmLabel="Remove"
          onConfirm={remove}
          onClose={() => setConfirm(false)}
        >
          {S.settings.removeDeviceNote}
        </Confirm>
      )}
    </li>
  );
}
