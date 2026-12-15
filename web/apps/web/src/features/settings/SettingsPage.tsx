import { useEffect, useState } from "react";
import { pairFromLink } from "@cadenza/core";
import { ErrorText } from "../../components/ErrorText.tsx";
import { AboutSection } from "./AboutSection.tsx";
import { AccessSection } from "./AccessSection.tsx";
import { DevicesSection } from "./DevicesSection.tsx";
import { MachinesSection } from "./MachinesSection.tsx";
import { Notice, useNotice } from "./Notice.tsx";
import { NotificationsSection } from "./NotificationsSection.tsx";
import { RequestsSection } from "./RequestsSection.tsx";
import { useSettings } from "./useSettings.ts";
import "./settings.css";

/**
 * Settings, one page (plan §5.10): your devices, machines and their sessions,
 * notifications, access, requests, server and about. `section` scrolls to
 * one of them (/settings/machines); a pairing link (?pair=CODE) opens
 * Pair a machine with the code filled in.
 */
export default function SettingsPage({ onLogout, section }: { onLogout: () => void; section?: string }) {
  const { store, state } = useSettings();
  const notice = useNotice();
  const [pairing, setPairing] = useState(() => pairFromLink(window.location.search).code !== "");
  useEffect(() => {
    if (section) document.getElementById(`set-${section}`)?.scrollIntoView?.({ block: "start" });
  }, [section]);
  return (
    <div className="set">
      <h1>Settings</h1>
      <ErrorText error={state.error} />
      {!state.loaded && <p className="set-hint loading">Loading…</p>}
      <DevicesSection />
      <MachinesSection store={store} state={state} say={notice.say} pairing={pairing} setPairing={setPairing} />
      <NotificationsSection say={notice.say} />
      <AccessSection store={store} state={state} say={notice.say} />
      <RequestsSection store={store} state={state} say={notice.say} />
      <AboutSection onLogout={onLogout} />
      <Notice message={notice.message} onDone={notice.clear} />
    </div>
  );
}
