import { useEffect, useState } from "react";
import { isAdmin, type SettingsStore } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { PendingPairing } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** How often the dialog asks for machines waiting on this server. */
const PENDING_POLL_MS = 2000;

/** The server lists at most this many waiting machines (GET /api/v1/discover/pending). */
const PENDING_LIST_MAX = 50;

function pairingLabel(p: PendingPairing): string {
  return p.name || p.hostname || "Machine";
}

function duplicateLabels(pending: readonly PendingPairing[]): string[] {
  const seen = new Map<string, { label: string; count: number }>();
  for (const p of pending) {
    const label = pairingLabel(p);
    const key = label.trim().toLowerCase();
    const row = seen.get(key);
    if (row) row.count++;
    else if (key) seen.set(key, { label, count: 1 });
  }
  return [...seen.values()].filter((r) => r.count > 1).map((r) => r.label);
}

/**
 * "Waiting on this network": pairings the server knows started on the local
 * network, refreshed while the dialog is open. Only admins on a Local-mode
 * server see it. Nothing is approved automatically: check the code against
 * the machine's terminal and press Approve; duplicate names are called out.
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
  const { client } = useServices();
  const [allowed, setAllowed] = useState(false);
  const [pending, setPending] = useState<PendingPairing[]>([]);
  useEffect(() => {
    let live = true;
    client.call("me").then(
      (me) => {
        if (live) setAllowed(isAdmin(me) && me.mode === "local");
      },
      () => {
        if (live) setAllowed(false);
      },
    );
    return () => {
      live = false;
    };
  }, [client]);
  useEffect(() => {
    if (!allowed) return;
    let live = true;
    const load = () =>
      store.pendingPairings().then(
        (rows) => {
          if (live) setPending(rows);
        },
        (e) => {
          // A member or a server that changed mode can't read this list: stop
          // polling instead of asking again every two seconds.
          if (live && e instanceof ApiError && (e.status === 401 || e.status === 403)) setAllowed(false);
        },
      );
    void load();
    const t = setInterval(load, pollMs);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [allowed, store, pollMs]);
  if (!allowed) return null;
  const duplicates = duplicateLabels(pending);
  const repeated = new Set(duplicates.map((name) => name.trim().toLowerCase()));
  return (
    <section className="set-discover" aria-labelledby="pair-waiting-title">
      <h3 id="pair-waiting-title" className="set-lbl">
        Waiting on this network
      </h3>
      {duplicates.length > 0 && (
        <p className="set-hint set-warning" role="alert">
          More than one machine is waiting as {duplicates.map((name) => `"${name}"`).join(", ")}. Check the code on each machine's terminal
          before approving.
        </p>
      )}
      {pending.length >= PENDING_LIST_MAX && (
        <p className="set-hint" role="note">
          More machines are waiting than fit here. If yours isn't listed, type the code from its terminal below.
        </p>
      )}
      {pending.length === 0 ? (
        <p className="set-hint" role="status">
          No machine is waiting for approval on this server.
        </p>
      ) : (
        <ul className="set-cells" aria-label="Waiting on this network">
          {pending.map((p) => {
            const label = pairingLabel(p);
            const clash = repeated.has(label.trim().toLowerCase());
            return (
              <li key={p.id} className="set-cell set-request">
                <span className="set-tx">
                  <span className="set-ink">
                    <b>{label}</b>
                    {p.hostname && p.hostname !== label && <span> · {p.hostname}</span>}
                  </span>
                  <small>
                    Code <b className="mono">{p.code}</b> · check it on the machine's terminal
                    {clash && <span className="set-warning"> · another waiting machine has this name</span>}
                  </small>
                </span>
                <span className="set-actions">
                  <button
                    type="button"
                    className="btn pri sm"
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
