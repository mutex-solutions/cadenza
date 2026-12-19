import { useCallback, useEffect, useState } from "react";
import type { Account, Me } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { AccountRow } from "./AccountRow.tsx";

/** Settings → Accounts, for admins: names, roles and usage, never content (R66). */
export function AccountList({ me }: { me: Me }) {
  const { client } = useServices();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("accounts").then(
      (r) => setAccounts(r.accounts),
      (e: unknown) => {
        setAccounts(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  const role = useAction(async (id: string, r: string) => {
    await client.call("account-role", { params: { id }, body: { role: r } });
    load();
  });
  const suspend = useAction(async (id: string, suspended: boolean) => {
    await client.call("account-suspend", { params: { id }, body: { suspended } });
    load();
  });
  return (
    <section className="set-section" aria-labelledby="accounts-title">
      <h2 id="accounts-title" className="set-lbl">
        Accounts
      </h2>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && accounts === null && <p className="set-hint">Loading…</p>}
      {accounts && (
        <ul className="set-cells" aria-label="Accounts">
          {accounts.map((a) => (
            <AccountRow
              key={a.id}
              me={me}
              account={a}
              busy={role.busy || suspend.busy}
              onRole={(id, r) => void role.run(id, r)}
              onSuspend={(id, s) => void suspend.run(id, s)}
            />
          ))}
        </ul>
      )}
      <ErrorText error={role.error ?? suspend.error} />
      <p className="set-note">Admins never see anyone&apos;s content, only what&apos;s attached to a report.</p>
    </section>
  );
}
