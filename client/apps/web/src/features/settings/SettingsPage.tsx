import { useEffect, useState } from "react";
import { pairFromLink } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import type { RouteProps } from "../../app/registry.ts";
import { useSession } from "../../app/session.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { AccountSettings } from "../accounts/AccountSettings.tsx";
import { PeopleSection, SourcesSection } from "../sharing/index.ts";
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
import { TextSizeSection } from "./TextSizeSection.tsx";
import { useSettings } from "./useSettings.ts";
import "./settings.css";

/**
 * Settings, one page (plan §5.10): your devices, machines and their sessions,
 * notifications, access, requests, server and about. The rest of the path
 * (/settings/machines) scrolls to one of them; a pairing link (?pair=CODE) opens
 * Pair a machine with the code filled in.
 */
export default function SettingsPage({ params }: RouteProps) {
  const section = params["*"] || undefined;
  const { logout } = useSession();
  const { store, state } = useSettings();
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
      <PageHeader crumbs={[{ label: S.menu.settings }]} />
      <div className="set">
        <h1>Settings</h1>
        <ErrorText error={state.error} />
        {!state.loaded && <p className="set-hint loading">Loading…</p>}
        <SigninSettings />
        <DevicesSection say={notice.say} />
        <MachinesSection store={store} state={state} say={notice.say} pairing={pairing} setPairing={setPairing} />
        <TextSizeSection />
        <NotificationsSection say={notice.say} />
        <AccessSection store={store} state={state} say={notice.say} />
        <RequestsSection store={store} state={state} say={notice.say} />
        <SourcesSection />
        <PeopleSection />
        <DataSection key={imports} say={notice.say} />
        <KeyboardSection />
        <AccountSettings onImported={imported} />
        <AboutSection onLogout={logout} />
        <Notice message={notice.message} onDone={notice.clear} />
      </div>
    </>
  );
}
