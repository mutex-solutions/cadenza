import { adminSection, adminSections, isAdmin, type AdminSection } from "@cadenza/app-state/web";
import type { Me } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import type { RouteProps } from "../../app/registry.ts";
import { Link } from "../../app/router.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { useSettingsLayout } from "../../app/useSettingsLayout.ts";
import { useMe } from "./AccountSettings.tsx";
import { AdminNav } from "./AdminNav.tsx";
import { InvitesSection } from "./InvitesSection.tsx";
import { ReportsSection } from "./ReportsSection.tsx";
import { SecurityLogSection } from "./SecurityLogSection.tsx";
import { ServerSection } from "./ServerSection.tsx";
import { SigninSection } from "./SigninSection.tsx";
import { UsersSection } from "./UsersSection.tsx";
import "../settings/settings.css";
import "./admin.css";

function NotFound({ path }: { path: string }) {
  return (
    <div className="lib-msg">
      <p role="heading" aria-level={1}>
        {S.app.notFound(path)}
      </p>
      <Link to="/">{S.app.goLibrary}</Link>
    </div>
  );
}

function Body({ section, me, reload }: { section: AdminSection; me: Me; reload: () => void }) {
  switch (section.key) {
    case "users":
      return <UsersSection me={me} />;
    case "invites":
      return <InvitesSection owner={me.role === "owner"} />;
    case "signin":
      return <SigninSection />;
    case "reports":
      return <ReportsSection />;
    case "log":
      return <SecurityLogSection />;
    case "server":
      return <ServerSection onModeChange={reload} />;
  }
}

/**
 * /admin: the server's own settings, for owners and admins. Anyone else gets "not found", as if it didn't exist
 * (the server refuses these calls to members anyway).
 */
export default function AdminPage({ params }: RouteProps) {
  const { me, reload, error } = useMe();
  const { narrow, page } = useSettingsLayout();
  const key = params["*"] ?? "";
  if (error) return <ErrorText error={error} onRetry={reload} />;
  if (!me) return <BackBar />;
  const path = `/admin${key ? `/${key}` : ""}`;
  if (!isAdmin(me)) return <NotFound path={path} />;
  const sections = adminSections(me.mode);
  const picked = key ? adminSection(me.mode, key) : null;
  if (key && !picked) return <NotFound path={path} />;
  const shown = picked ?? (narrow ? null : sections[0]);
  return (
    <>
      {narrow && picked ? <BackBar to="/admin" label="Admin" title={picked.label} /> : <BackBar title="Admin" />}
      <div ref={page} className={`set-page${narrow ? "" : " wide"}`}>
        {(!narrow || !shown) && (
          <>
            <div className="set-head">
              <h1>Admin</h1>
              <p className="set-note">This server&apos;s settings. Only owners and admins see this.</p>
            </div>
            <div className="set-side">
              <AdminNav sections={sections} current={shown?.key ?? null} />
            </div>
          </>
        )}
        {shown && (
          <div className="set set-pane" key={shown.key}>
            <h1 className="set-title" tabIndex={-1}>
              {shown.label}
            </h1>
            <div className="set-pane-body">
              <Body section={shown} me={me} reload={reload} />
            </div>
          </div>
        )}
      </div>
    </>
  );
}
