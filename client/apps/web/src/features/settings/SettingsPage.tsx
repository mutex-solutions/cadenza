import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { isAdmin } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import type { RouteProps } from "../../app/registry.ts";
import { Link, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useSession } from "../../app/session.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { useSettingsLayout } from "../../app/useSettingsLayout.ts";
import AccountUsage from "../../app/AccountUsage.tsx";
import { AccountData, useMe } from "../accounts/AccountSettings.tsx";
import { keyScreens } from "../keys/switch.ts";
import { useKeyScreens } from "../keys/useKeyScreens.ts";
import { PeopleSection, SourcesSection } from "../sharing/index.ts";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";
import { SourcesSettings } from "../sources/SourcesSettings.tsx";
import { sourceNames } from "../sources/sourceNames.ts";
import { useSources } from "../sources/useSources.ts";
import { DevicesPanel, SigninSettings } from "../signin/index.ts";
import { AboutSection } from "./AboutSection.tsx";
import { AccessSection } from "./AccessSection.tsx";
import { DataSection } from "./DataSection.tsx";
import { DevicesSection } from "./DevicesSection.tsx";
import { HomePassword } from "./HomePassword.tsx";
import { KeyboardSection } from "./KeyboardSection.tsx";
import { NotesSection } from "./NotesSection.tsx";
import { MachinesSection } from "./MachinesSection.tsx";
import { Notice, useNotice } from "./Notice.tsx";
import { NotificationsSection } from "./NotificationsSection.tsx";
import { PicturesSection } from "./PicturesSection.tsx";
import { RequestsSection } from "./RequestsSection.tsx";
import { chipLine, pickSection, settingsGroups, type SectionKey } from "./sections.ts";
import { SettingsNav } from "./SettingsNav.tsx";
import { StyleSection } from "./StyleSection.tsx";
import { TextSizeSection } from "./TextSizeSection.tsx";
import { useKeepPlace } from "./useKeepPlace.ts";
import { useServerCaps } from "./useServerCaps.ts";
import { useSettings } from "./useSettings.ts";
import "./settings.css";

/**
 * Settings: a rail of sections beside the open one; on a phone the rail is a list and each section a page of its
 * own with Back. /settings/<section> opens a section (old section ids still work); ?pair=CODE opens Pair a CLI with
 * the code filled in.
 */
export default function SettingsPage({ params }: RouteProps) {
  const [key, part] = (params["*"] || "").split("/");
  const { client } = useServices();
  const { logout, accountDeleted } = useSession();
  const { store, state } = useSettings();
  const { me, error: meError } = useMe();
  const { version, show } = useServerCaps(me?.role);
  const st = useSources();
  const { narrow, page } = useSettingsLayout();
  const notice = useNotice();
  const [pairing, setPairing] = useState(() => new URLSearchParams(window.location.search).has("pair"));
  // An import replaces the access level and retention: reload them, and
  // remount the Data section so it reads its retention again.
  const [imports, setImports] = useState(0);
  const imported = () => {
    void store.load();
    setImports((n) => n + 1);
  };
  const mode = version?.mode ?? "";
  const name = sourceNames(st).name("") ?? st.homeName;
  const pictures = !!version?.features?.includes("pictures");
  const keys = useKeyScreens(client, show ? client.baseUrl || location.origin : undefined, keyScreens);
  const groups = settingsGroups({
    name,
    mode,
    notifications: !!show?.notifications,
    pictures,
    sources: st.enabled,
    keys: keys.screens ?? undefined,
  });
  const picked = pickSection(groups, key || (pairing ? "clients" : ""));
  const shown = picked ?? (narrow ? null : (groups[0]?.sections[0] ?? null));
  const others = st.enabled ? st.sources.map(({ source }) => ({ id: source.id, name: source.name, url: source.url })) : [];
  const canonical = show && picked && key && key !== picked.key ? picked.key : null;
  // An old link lands on the section's own address, once the server's mode says whether that is Server or Account.
  useEffect(() => {
    if (canonical) navigate(`/settings/${canonical}${location.search}`, { replace: true });
  }, [canonical]);
  const pane = useKeepPlace(show ? shown?.key : undefined);

  if (key && !picked && show && !(key === "agent-keys" && keys.loading))
    return (
      <div className="lib-msg">
        <p role="heading" aria-level={1}>
          {S.app.notFound(`/settings/${params["*"]}`)}
        </p>
        <Link to="/">{S.app.goLibrary}</Link>
      </div>
    );
  const body = (k: SectionKey) => {
    switch (k) {
      case "appearance":
        return (
          <>
            <StyleSection />
            <TextSizeSection />
          </>
        );
      case "keyboard":
        return <KeyboardSection />;
      case "notes":
        return <NotesSection />;
      case "sync":
        return <SettingsSyncSection say={notice.say} />;
      case "web-sources":
        return <SourcesSettings />;
      case "clients":
        return (
          <section className="set-section set-group" aria-label="Devices">
            <p className="set-note set-before">What has access to {name}: phones, browsers and CLIs.</p>
            {show?.trustedDevices && <DevicesSection say={notice.say} />}
            {show?.signin && <DevicesPanel say={notice.say} />}
            <MachinesSection
              store={store}
              state={state}
              local={!!show?.trustedDevices}
              say={notice.say}
              pairing={pairing}
              setPairing={setPairing}
            />
          </section>
        );
      case "access":
        return (
          <>
            <AccessSection store={store} state={state} say={notice.say} />
            <RequestsSection store={store} state={state} say={notice.say} />
          </>
        );
      case "sharing":
        return <SourcesSection name={name} publicMode={mode === "public"} hosted={!version?.hosted_off} />;
      case "pictures":
        return <PicturesSection say={notice.say} />;
      case "people":
        return <PeopleSection />;
      case "notifications":
        return <NotificationsSection say={notice.say} />;
      case "agent-keys":
        return keys.screens && <keys.screens.KeySettings key={part} part={part} />;
      case "server":
      case "account": {
        // Not before it is known what stands above them: they would be drawn anew, and lose the keyboard's place.
        const details = !!show && (!!me || !!meError) && (
          <>
            {isAdmin(me) && <AdminLink />}
            <AboutSection version={version} onLogout={logout} />
          </>
        );
        return (
          <>
            {show?.signin && <SigninSettings passkeys={show.passkeys} />}
            <AccountUsage refresh={imports} publicMode={mode === "public"} admin={!!show?.admin} />
            {me && <AccountData me={me} onImported={imported} onDeleted={accountDeleted} />}
            <DataSection key={imports} say={notice.say} />
            {mode === "local" && me?.role === "owner" ? <HomePassword>{details}</HomePassword> : details}
          </>
        );
      }
    }
  };

  const chip = (
    <p className="set-chip mono" title="The source these settings belong to">
      {chipLine(st.homeName, location.host, mode)}
    </p>
  );
  return (
    <>
      {narrow && shown ? <BackBar to="/settings" label={S.menu.settings} title={shown.label} /> : <BackBar title={S.menu.settings} />}
      <div ref={page} className={`set-page${narrow ? "" : " wide"}`}>
        {(!narrow || !shown) && (
          <>
            <div className="set-head">
              <h1>Settings</h1>
              {chip}
            </div>
            <div className="set-side">
              <SettingsNav groups={groups} current={shown?.key ?? null} others={others} />
            </div>
          </>
        )}
        {shown && (
          <div ref={pane} className="set set-pane">
            {narrow && chip}
            <PaneTitle title={shown.label} />
            <ErrorText error={state.error} />
            {/* Server becomes Account once the mode is known: the same section, so what is in it stays. */}
            <div key={shown.key === "account" ? "server" : shown.key} className="set-pane-body">
              {body(shown.key)}
            </div>
            {!state.loaded && <p className="set-hint loading">Loading…</p>}
          </div>
        )}
        <Notice message={notice.message} onDone={notice.clear} />
      </div>
    </>
  );
}

/** The open section's title; a section's own first label that says the same thing is hidden under it. */
function PaneTitle({ title }: { title: string }) {
  const ref = useRef<HTMLHeadingElement>(null);
  useLayoutEffect(() => {
    const body = ref.current?.parentElement?.querySelector(".set-pane-body");
    if (!body) return;
    const mark = () => {
      const first = body.querySelector(".set-lbl");
      body.querySelectorAll(".set-same").forEach((h) => h !== first && h.classList.remove("set-same"));
      first?.classList.toggle("set-same", first.textContent?.trim() === title);
    };
    mark();
    if (typeof MutationObserver !== "function") return;
    const mo = new MutationObserver(mark);
    mo.observe(body, { childList: true, subtree: true });
    return () => mo.disconnect();
  }, [title]);
  return (
    <h1 ref={ref} className="set-title" tabIndex={-1}>
      {title}
    </h1>
  );
}

function AdminLink() {
  return (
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
  );
}
