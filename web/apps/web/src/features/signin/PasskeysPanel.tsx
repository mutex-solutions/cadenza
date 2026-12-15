import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { PasskeyView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/** Your passkeys: add one, remove one, and get new recovery codes. */
export function PasskeysPanel() {
  const { client } = useServices();
  const [list, setList] = useState<PasskeyView[] | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const load = useCallback(() => {
    client.call("passkeys").then(
      (r) => setList(r.passkeys),
      () => setList([]),
    );
  }, [client]);
  useEffect(load, [load]);
  const add = usePasskeyAdder((c) => {
    if (c?.length) setCodes(c);
    load();
  });
  const remove = useAction(async (id: string) => {
    await client.call("passkey-remove", { params: { id } });
    load();
  });
  const fresh = useAction(async () => setCodes((await client.call("recovery-codes-new")).codes));
  return (
    <section className="panel" aria-labelledby="passkeys-title">
      <h2 id="passkeys-title">Your passkeys</h2>
      {list?.length === 0 && <p className="small muted">None yet. A passkey is the safest way to sign in.</p>}
      {list && list.length > 0 && (
        <ul className="list" aria-label="Passkeys">
          {list.map((p) => (
            <li key={p.id} className="row">
              <div style={{ flex: 1 }}>
                <strong>{p.name}</strong>
                <div className="small muted">
                  {p.synced ? "Synced" : "This device only"} · added {timeAgo(p.created_at)}
                </div>
              </div>
              <button className="danger" onClick={() => void remove.run(p.id)} aria-label={`Remove ${p.name}`}>
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="row" style={{ marginTop: 12 }}>
        <button className="primary" onClick={() => void add.run()} disabled={add.busy}>
          Add a passkey
        </button>
        {list && list.length > 0 && <button onClick={() => void fresh.run()}>New recovery codes</button>}
      </div>
      <ErrorText error={add.error ?? remove.error ?? fresh.error} />
      {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
    </section>
  );
}
