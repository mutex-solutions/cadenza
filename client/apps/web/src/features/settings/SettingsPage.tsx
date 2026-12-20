import { useEffect, useState } from "react";
import { isAdmin } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import type { RouteProps } from "../../app/registry.ts";
import { Link } from "../../app/router.tsx";
import { useSession } from "../../app/session.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { AccountData, useMe } from "../accounts/AccountSettings.tsx";
import { PeopleSection, SourcesSection } from "../sharing/index.ts";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";
import { SourcesSettings } from "../sources/SourcesSettings.tsx";
import { SigninSettings } from "../signin/index.ts";
import { AboutSection } from "./AboutSection.tsx";
import { AccessSection } from "./AccessSection.tsx";
import { DataSection } from "./DataSection.tsx";
import { DevicesSection } from "./DevicesSection.tsx";
import { KeyboardSection } from "./KeyboardSection.tsx";
import { MachinesSection } from "./MachinesSection.tsx";
import { Notice, useNotice } from "./Notice.tsx";
import { NotificationsSection } from "./NotificationsSection.tsx";
import { RequestsSection } from "./RequestsSection.tsx";
import { StyleSection } from "./StyleSection.tsx";
import { TextSizeSection } from "./TextSizeSection.tsx";
import { useServerCaps } from "./useServerCaps.ts";
import { useSettings } from "./useSettings.ts";
import "./settings.css";

/**
 * Settings, one page in the mock's order (app-web.html renderSettings): how
 * it looks, sources, your sign-in, machines, notifications, access, people,
 * data, keyboard, server and about, leaving out what doesn't apply to this
 * person, server and mode (visibleSettings). The server's own settings
 * are in /admin, linked here for admins only. The rest
 * of the path (/settings/machines) scrolls to one of them; a pairing link
 * (?pair=CODE) opens Pair a CLI with the code filled in; a bare ?pair opens it empty.
 */
export default function SettingsPage({ params }: RouteProps) {
  const section = params["*"] || undefined;
  const { logout } = useSession();
  const { store, state } = useSettings();
  const { me } = useMe();
  const { version, show } = useServerCaps();
  const notice = useNotice();
  const [pairing, setPairing] = useState(() => new URLSearchParams(window.location.search).has("pair"));
  // An import replaces the access level and retention: reload them, and
  // remount the Data section so it reads its retention again.
  const [imports, setImports] = useState(0);
  const imported = () => {
    void store.load();
    setImports((n) => n + 1);
  };
  const ready = !!show;
  useEffect(() => {
    if (section && ready) document.getElementById(`set-${section}`)?.scrollIntoView?.({ block: "start" });
  }, [section, ready]);
  return (
    <>
      <BackBar title={S.menu.settings} />
      <div className="set">
        <h1>Settings</h1>
        <ErrorText error={state.error} />
        {!state.loaded && <p className="set-hint loading">Loading…</p>}
        {/* Two scopes (round 1): what belongs to this browser, then the server this web app comes from. */}
        <ScopeHeading title="This browser" hint="Kept in this browser; Settings sync can share it with your other devices." />
        <StyleSection />
        <TextSizeSection />
        <SettingsSyncSection say={notice.say} />
        <KeyboardSection />
        <SourcesSettings />
        <ScopeHeading
          title={`This server · ${location.host}`}
          hint="Everything below belongs to this server, for every device that uses it."
        />
        <SourcesSection hosted={!version?.hosted_off} />
        {show?.signin && <SigninSettings passkeys={show.passkeys} />}
        <section className="set-section set-group" aria-labelledby="set-clients">
          <h2 id="set-clients" className="set-lbl">
            Clients
          </h2>
          <p className="set-note set-before">What has access to this server: phones, browsers and CLIs.</p>
          {show?.trustedDevices && <DevicesSection say={notice.say} />}
          <MachinesSection store={store} state={state} say={notice.say} pairing={pairing} setPairing={setPairing} />
        </section>
        {show?.notifications && <NotificationsSection say={notice.say} />}
        <AccessSection store={store} state={state} say={notice.say} />
        <RequestsSection store={store} state={state} say={notice.say} />
        <PeopleSection />
        <DataSection key={imports} say={notice.say} />
        {me && <AccountData me={me} onImported={imported} onDeleted={logout} />}
        {isAdmin(me) && (
          <section className="set-section" aria-labelledby="set-admin">
            <h2 id="set-admin" className="set-lbl">
              Admin
            </h2>
            <div className="set-cells">
              <Link to="/admin" className="set-cell">
                <span className="set-tx">
                  <span className="set-ink">Server admin</span>
                  <small>Manage users, reports and server settings.</small>
                </span>
                <span className="set-chev" aria-hidden="true">
                  <Icon name="chev" size={18} />
                </span>
              </Link>
            </div>
          </section>
        )}
        <AboutSection version={version} onLogout={logout} />
        <Notice message={notice.message} onDone={notice.clear} />
      </div>
    </>
  );
}

/** A heading for one scope of Settings: this browser, or this server. */
function ScopeHeading({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="set-scope">
      <p className="set-scope-title" role="heading" aria-level={2}>
        {title}
      </p>
      <p className="set-scope-hint">{hint}</p>
    </div>
  );
}
