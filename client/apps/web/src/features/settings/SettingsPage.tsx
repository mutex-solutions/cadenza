import { useEffect, useState } from "react";
import { pairFromLink } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import type { RouteProps } from "../../app/registry.ts";
import { useSession } from "../../app/session.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { AccountData, useMe } from "../accounts/AccountSettings.tsx";
import { PeopleSection, SourcesSection } from "../sharing/index.ts";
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
import { useSettings } from "./useSettings.ts";
import "./settings.css";

/**
 * Settings, one page in the mock's order (app-web.html renderSettings): how
 * it looks, sources, your sign-in, machines, notifications, access, people,
 * data, keyboard, server and about. The server's own settings are in /admin. The rest
 * of the path (/settings/machines) scrolls to one of them; a pairing link
 * (?pair=CODE) opens Pair a machine with the code filled in.
 */
export default function SettingsPage({ params }: RouteProps) {
  const section = params["*"] || undefined;
  const { logout } = useSession();
  const { store, state } = useSettings();
  const { me } = useMe();
  const notice = useNotice();
  const [pairing, setPairing] = useState(() => pairFromLink(window.location.search).code !== "");
  // An import replaces the access level and retention: reload them, and
  // remount the Data section so it reads its retention again.
  const [imports, setImports] = useState(0);
  const imported = () => {
    void store.load();
    setImports((n) => n + 1);
  };
  useEffect(() => {
    if (section) document.getElementById(`set-${section}`)?.scrollIntoView?.({ block: "start" });
  }, [section]);
  return (
    <>
      <BackBar title={S.menu.settings} />
      <div className="set">
        <h1>Settings</h1>
        <ErrorText error={state.error} />
        {!state.loaded && <p className="set-hint loading">Loading…</p>}
        <StyleSection />
        <TextSizeSection />
        <SourcesSection>
          <SourcesSettings />
        </SourcesSection>
        <SigninSettings />
        <DevicesSection say={notice.say} />
        <MachinesSection store={store} state={state} say={notice.say} pairing={pairing} setPairing={setPairing} />
        <NotificationsSection say={notice.say} />
        <AccessSection store={store} state={state} say={notice.say} />
        <RequestsSection store={store} state={state} say={notice.say} />
        <PeopleSection />
        <DataSection key={imports} say={notice.say} />
        {me && <AccountData me={me} onImported={imported} />}
        <KeyboardSection />
        <AboutSection onLogout={logout} />
        <Notice message={notice.message} onDone={notice.clear} />
      </div>
    </>
  );
}
