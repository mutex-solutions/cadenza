import { useCallback, useEffect, useState } from "react";
import { needsFreshSignIn, signInAgain, timeAgo } from "@cadenza/app-state";
import type { CompanyAccount as Company, PasskeyView } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { passkeyUsedPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { CompanyAccount } from "./CompanyAccount.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/**
 * Your passkeys and recovery codes. When this server takes no new passkeys (e.g. SSO only), existing ones can
 * still be removed and their codes renewed; with none, the panel is hidden. Changing them needs a sign-in from the
 * last 10 minutes; when it is older, the panel offers Sign in again. The company account comes with the same answer and
 * stands below.
 */
export function PasskeysPanel({ canAdd = true, go = (url) => location.assign(url) }: { canAdd?: boolean; go?: (url: string) => void }) {
  const { client } = useServices();
  const [stale, setStale] = useState(false);
  // Runs a change, noting when the server wants a fresh sign-in first.
  const guarded = async <T,>(change: () => Promise<T>): Promise<T> => {
    setStale(false);
    try {
      return await change();
    } catch (e) {
      setStale(needsFreshSignIn(e));
      throw e;
    }
  };
  const [oldCodes, setOldCodes] = useState(false);
  const [list, setList] = useState<PasskeyView[] | null>(null);
  const [company, setCompany] = useState<Company>();
  const [error, setError] = useState<unknown>(null);
  const [removing, setRemoving] = useState<PasskeyView | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("passkeys").then(
      (r) => {
        setList(r.passkeys);
        setOldCodes(!!r.old_recovery_codes);
        setCompany(r.sso);
      },
      (e: unknown) => {
        setList(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(() => {
    load();
    // Set each time a passkey is added, here or from the notice in the library.
    return passkeyUsedPref.subscribe(load);
  }, [load]);
  const add = usePasskeyAdder((c) => {
    if (c?.length) setCodes(c);
  }, guarded);
  const fresh = useAction(() =>
    guarded(async () => {
      setCodes((await client.call("recovery-codes-new")).codes);
      setOldCodes(false);
    }),
  );
  const below = company && <CompanyAccount company={company} go={go} />;
  if (!canAdd && !error && !oldCodes && !list?.length) return below;
  return (
    <>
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
                  {p.legacy && "May not ask for your PIN, face or fingerprint · "}
                  {p.synced ? "Synced" : "This device only"} · added {timeAgo(p.created_at)}
                </small>
              </span>
              <button type="button" className="set-link bad" onClick={() => setRemoving(p)} aria-label={`Remove ${p.name}`}>
                Remove
              </button>
            </li>
          ))}
          {canAdd && !error && list?.length === 0 && (
            <li className="set-cell">
              <span className="set-tx">
                <small>None yet. A passkey is the safest way to sign in.</small>
              </span>
            </li>
          )}
          {canAdd && (
            <li>
              <button type="button" className="set-cell set-add" onClick={() => void add.run()} disabled={add.busy}>
                <Icon name="plus" size={18} />
                Add a passkey
              </button>
            </li>
          )}
          {list && (list.length > 0 || oldCodes) && (
            <li>
              <button type="button" className="set-cell" onClick={() => void fresh.run()} disabled={fresh.busy}>
                <span className="set-tx">
                  New recovery codes<small>{oldCodes && "Replace your shorter codes. "}The old ones stop working.</small>
                </span>
              </button>
            </li>
          )}
        </ul>
        <ErrorText error={add.error ?? fresh.error} />
        {stale && (
          <p className="set-note">
            Changing passkeys or recovery codes needs a sign-in from the last 10 minutes.{" "}
            <Button variant="link" onClick={() => void signInAgain(client, go, location.pathname)}>
              Sign in again
            </Button>
          </p>
        )}
        {removing && (
          <Confirm
            title={`Remove passkey “${removing.name}”?`}
            confirmLabel="Remove"
            danger
            onClose={() => setRemoving(null)}
            onConfirm={async () => {
              await guarded(() => client.call("passkey-remove", { params: { id: removing.id } }));
              load();
            }}
          >
            <p>You can no longer sign in with this passkey on this account. You can add it again later.</p>
          </Confirm>
        )}
        {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
      </section>
      {below}
    </>
  );
}
