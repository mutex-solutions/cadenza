import { useCallback, useEffect, useState } from "react";
import type { Account, Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { AccountRow } from "./AccountRow.tsx";

/** Settings → Accounts, for admins: names, roles and usage, never content (R66). */
export function AccountList({ me }: { me: Me }) {
  const { client } = useServices();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const load = useCallback(() => {
    client.call("accounts").then(
      (r) => setAccounts(r.accounts),
      () => setAccounts([]),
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
    <section className="panel" aria-labelledby="accounts-title">
      <h2 id="accounts-title">Accounts</h2>
      {accounts === null && <p className="muted small">Loading…</p>}
      {accounts && (
        <ul className="list" aria-label="Accounts">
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
      <p className="small muted set-note">Admins never see anyone&apos;s content, only what&apos;s attached to a report.</p>
    </section>
  );
}
