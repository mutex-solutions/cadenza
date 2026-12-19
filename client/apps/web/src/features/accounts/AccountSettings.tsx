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

/** The signed-in account, and a way to read it again (after a mode change). */
export function useMe(): { me: Me | null; reload: () => void } {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  const reload = useCallback(() => {
    client.call("me").then(setMe, () => undefined);
  }, [client]);
  useEffect(reload, [reload]);
  return { me, reload };
}

/**
 * Settings → Server mode for everyone (changed by admins), with Invites under
 * it for admins in Public mode (ADR-0011).
 */
export function ServerSettings({ me, onChange }: { me: Me; onChange: () => void }) {
  const admin = isAdmin(me);
  return (
    <>
      <ServerMode canChange={admin} onChange={onChange} />
      {admin && me.mode === "public" && <Invites />}
    </>
  );
}

/** Settings → Accounts, Reports and Content reports, for admins only. */
export function AdminSettings({ me }: { me: Me }) {
  if (!isAdmin(me)) return null;
  return (
    <>
      <AccountList me={me} />
      <Reports />
      <ContentReports />
    </>
  );
}

/**
 * Settings → Data's export and import, under the retention choice; onImported
 * runs after an import, so the page can reload what it replaced.
 */
export function AccountData({ me, onImported }: { me: Me; onImported?: () => void }) {
  return <DataSection account={me.owner_id} onImported={onImported} />;
}
