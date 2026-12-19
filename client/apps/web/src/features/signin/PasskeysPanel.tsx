import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { PasskeyView } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/** Your passkeys: add one, remove one, and get new recovery codes. */
export function PasskeysPanel() {
  const { client } = useServices();
  const [list, setList] = useState<PasskeyView[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [removing, setRemoving] = useState<PasskeyView | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("passkeys").then(
      (r) => setList(r.passkeys),
      (e: unknown) => {
        setList(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  const add = usePasskeyAdder((c) => {
    if (c?.length) setCodes(c);
    load();
  });
  const fresh = useAction(async () => setCodes((await client.call("recovery-codes-new")).codes));
  return (
    <section className="set-section" aria-labelledby="passkeys-title">
      <h2 id="passkeys-title" className="set-lbl">
        Your passkeys
      </h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      <ul className="set-cells" aria-label="Passkeys">
        {(list ?? []).map((p) => (
          <li key={p.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{p.name}</span>
              <small>
                {p.synced ? "Synced" : "This device only"} · added {timeAgo(p.created_at)}
              </small>
            </span>
            <button type="button" className="set-link bad" onClick={() => setRemoving(p)} aria-label={`Remove ${p.name}`}>
              Remove
            </button>
          </li>
        ))}
        {!error && list?.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>None yet. A passkey is the safest way to sign in.</small>
            </span>
          </li>
        )}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => void add.run()} disabled={add.busy}>
            <Icon name="plus" size={18} />
            Add a passkey
          </button>
        </li>
        {list && list.length > 0 && (
          <li>
            <button type="button" className="set-cell" onClick={() => void fresh.run()} disabled={fresh.busy}>
              <span className="set-tx">
                New recovery codes<small>The old ones stop working.</small>
              </span>
            </button>
          </li>
        )}
      </ul>
      <ErrorText error={add.error ?? fresh.error} />
      {removing && (
        <Confirm
          title={`Remove passkey “${removing.name}”?`}
          confirmLabel="Remove"
          danger
          onClose={() => setRemoving(null)}
          onConfirm={async () => {
            await client.call("passkey-remove", { params: { id: removing.id } });
            load();
          }}
        >
          <p>You can no longer sign in with this passkey on this account. You can add it again later.</p>
        </Confirm>
      )}
      {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
    </section>
  );
}
