import { isAdmin } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { Link } from "../../app/router.tsx";
import { SigninMethodsPanel } from "../signin/index.ts";
import { AdminSettings, ServerSettings, useMe } from "./AccountSettings.tsx";
import "../settings/settings.css";

/**
 * /admin: the server's own settings, for admins only, in the Settings look:
 * the server and its mode, sign-in methods, invites, accounts and reports.
 * Anyone else gets "not found", as if it didn't exist (the server refuses
 * these calls to members anyway).
 */
export default function AdminPage() {
  const { me, reload } = useMe();
  if (!me) return <BackBar />;
  if (!isAdmin(me)) {
    return (
      <div className="lib-msg">
        <p>{S.app.notFound("/admin")}</p>
        <Link to="/">{S.app.goLibrary}</Link>
      </div>
    );
  }
  return (
    <>
      <BackBar title="Admin" />
      <div className="set">
        <h1>Admin</h1>
        <p className="set-note set-lede">This server&apos;s settings. Only admins see this page.</p>
        <ServerSettings me={me} onChange={reload} />
        <SigninMethodsPanel />
        <AdminSettings me={me} />
      </div>
    </>
  );
}
