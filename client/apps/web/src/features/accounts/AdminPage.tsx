import { useEffect, useState } from "react";
import { adminSection, adminSections, isAdmin, type AdminSection } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import type { RouteProps } from "../../app/registry.ts";
import { Link } from "../../app/router.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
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

const WIDE = "(min-width: 56rem)";

/** Whether the window is wide enough for the section menu beside the section. */
function useWide(): boolean {
  const query = () => typeof matchMedia === "function" && matchMedia(WIDE).matches;
  const [wide, setWide] = useState(query);
  useEffect(() => {
    if (typeof matchMedia !== "function") return;
    const mq = matchMedia(WIDE);
    const on = () => setWide(mq.matches);
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);
  return wide;
}

function NotFound({ path }: { path: string }) {
  return (
    <div className="lib-msg">
      <p>{S.app.notFound(path)}</p>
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
 * /admin: the server's own settings, apart from Settings, for owners and
 * admins. A section menu (Users, Invites, Sign-up and sign-in, Content
 * reports, Security log, Server) sits beside the open section on a wide
 * window; on a phone /admin is the menu and each section is its own page
 * with "‹ Admin". Anyone else gets "not found", as if it didn't exist
 * (the server refuses these calls to members anyway).
 */
export default function AdminPage({ params }: RouteProps) {
  const { me, reload, error } = useMe();
  const wide = useWide();
  const key = params["*"] ?? "";
  if (error) return <ErrorText error={error} onRetry={reload} />;
  if (!me) return <BackBar />;
  const path = `/admin${key ? `/${key}` : ""}`;
  if (!isAdmin(me)) return <NotFound path={path} />;
  const sections = adminSections(me.mode);
  const picked = key ? adminSection(me.mode, key) : null;
  if (key && !picked) return <NotFound path={path} />;
  const shown = picked ?? (wide ? sections[0] : null);
  return (
    <>
      {!wide && picked ? <BackBar to="/admin" label="Admin" title={picked.label} /> : <BackBar title="Admin" />}
      <div className={`adm${wide ? " wide" : ""}`}>
        {(wide || !shown) && (
          <div className="adm-side">
            <h1>Admin</h1>
            <p className="set-note adm-lede">This server&apos;s settings. Only owners and admins see this.</p>
            <AdminNav sections={sections} current={shown?.key ?? null} />
          </div>
        )}
        {shown && (
          <div className="set adm-main" key={shown.key}>
            <h1 className="adm-title">{shown.label}</h1>
            <Body section={shown} me={me} reload={reload} />
          </div>
        )}
      </div>
    </>
  );
}
