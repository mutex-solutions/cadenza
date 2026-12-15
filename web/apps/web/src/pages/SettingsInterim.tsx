import { S } from "@cadenza/strings";
import type { RouteProps } from "../app/registry.ts";
import { useSession } from "../app/session.tsx";
import { PageHeader } from "../app/shell/PageHeader.tsx";
import MachinesPage from "./Machines.tsx";
import SettingsPage from "./Settings.tsx";

/**
 * /settings and /settings/machines with the v0.1 screens inside the new
 * shell, until the v0.2 Settings (src/features/settings) replaces them.
 */
export default function SettingsInterim({ params }: RouteProps) {
  const { logout } = useSession();
  const machines = params["*"] === "machines";
  return (
    <>
      <PageHeader
        crumbs={machines ? [{ label: S.menu.settings, to: "/settings" }, { label: S.menu.machines }] : [{ label: S.menu.settings }]}
      />
      <div className="legacy page-pad">{machines ? <MachinesPage /> : <SettingsPage onLogout={logout} />}</div>
    </>
  );
}
