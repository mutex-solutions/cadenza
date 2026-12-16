import { useEffect, useState } from "react";
import type { PendingPairing } from "@cadenza/app-transport/api";
import type { SettingsStore } from "@cadenza/app-state";

/** How often the dialog asks for machines waiting on this server. */
const PENDING_POLL_MS = 2000;

function pairingLabel(p: PendingPairing): string {
  return p.name || p.hostname || "Machine";
}

/**
 * "Waiting on this network": pairings the server knows are waiting, refreshed
 * while the dialog is open. Nothing is approved automatically: check the code
 * against the machine's terminal and press Approve.
 */
export function DiscoverPairings({
  store,
  busy,
  onApprove,
  pollMs = PENDING_POLL_MS,
}: {
  store: SettingsStore;
  busy: boolean;
  onApprove: (code: string, name: string) => void;
  pollMs?: number;
}) {
  const [pending, setPending] = useState<PendingPairing[]>([]);
  useEffect(() => {
    let live = true;
    const load = () =>
      store.pendingPairings().then(
        (rows) => {
          if (live) setPending(rows);
        },
        () => undefined,
      );
    void load();
    const t = setInterval(load, pollMs);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [store, pollMs]);
  return (
    <section className="set-discover" aria-labelledby="pair-waiting-title">
      <h3 id="pair-waiting-title" className="set-lbl">
        Waiting on this network
      </h3>
      {pending.length === 0 ? (
        <p className="set-hint" role="status">
          No machine is waiting for approval on this server.
        </p>
      ) : (
        <ul className="set-cells" aria-label="Waiting on this network">
          {pending.map((p) => {
            const label = pairingLabel(p);
            return (
              <li key={p.id} className="set-cell set-request">
                <span className="set-tx">
                  <span className="set-ink">
                    <b>{label}</b>
                    {p.hostname && p.hostname !== label && <span> · {p.hostname}</span>}
                  </span>
                  <small>
                    Code <b className="mono">{p.code}</b> · check it on the machine's terminal
                  </small>
                </span>
                <span className="set-actions">
                  <button
                    type="button"
                    className="primary"
                    disabled={busy}
                    aria-label={`Approve ${label}`}
                    onClick={() => onApprove(p.code, label)}
                  >
                    Approve
                  </button>
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
