import { useCallback, useEffect, useState } from "react";
import { isAdmin } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { AccountList } from "./AccountList.tsx";
import { ContentReports } from "./ContentReports.tsx";
import { DataSection } from "./DataSection.tsx";
import { Invites } from "./Invites.tsx";
import { Reports } from "./Reports.tsx";
import { ServerMode } from "./ServerMode.tsx";
import "./accounts.css";

/**
 * The Settings sections for modes and accounts (ADR-0011): Server mode for
 * everyone (changed by admins), Accounts, Invites, Content reports and Reports for admins,
 * and Data (export and import). onImported runs after an import, so the
 * page can reload what it replaced.
 */
export function AccountSettings({ onImported }: { onImported?: () => void }) {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  const load = useCallback(() => {
    client.call("me").then(setMe, () => undefined);
  }, [client]);
  useEffect(load, [load]);
  if (!me) return null;
  const admin = isAdmin(me);
  return (
    <div className="legacy acc">
      <ServerMode canChange={admin} onChange={load} />
      {admin && <AccountList me={me} />}
      {admin && me.mode === "public" && <Invites />}
      {admin && <ContentReports />}
      {admin && <Reports />}
      <DataSection account={me.owner_id} onImported={onImported} />
    </div>
  );
}
