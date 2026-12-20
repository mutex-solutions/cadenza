import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { AccessSection } from "./AccessSection";
import { AccountEmailSection } from "./AccountEmailSection";
import { DataSection } from "./DataSection";
import { MachinesSection } from "./MachinesSection";
import { SignInSection } from "./SignInSection";
import { DevicesSection } from "./DevicesSection";
import { MutedRequestsSection } from "./MutedRequestsSection";
import { NotificationPrefs } from "./NotificationPrefs";
import { NotificationsSection } from "./NotificationsSection";
import { PeopleSection } from "./PeopleSection";
import { PublicCopiesSection } from "./PublicCopiesSection";
import { ServerSection } from "./ServerSection";
import { SettingsErrors } from "./settingsErrors";
import { useServerInfo } from "./useServerInfo";

/**
 * One signed-in source's sections in Settings, filtered (v0.2.7): only what
 * this user, server and mode can use. A section the server can't use (no
 * push, Local-only devices on a Public server) is left out with its header;
 * until the server answers, the sections show as they always did.
 */
export function SourceSettings(props: { name: string; many: boolean; hasClient: boolean }) {
  const info = useServerInfo();
  const { serverUrl } = useApp();
  const show = info?.visible;
  const named = (label: string) => (props.many ? `${label} · ${props.name}` : label);
  return (
    <SettingsErrors>
      {props.hasClient ? <AccountEmailSection /> : null}
      {/* The mock's order: how you get in, machines, notifications, access, data, then the server. */}
      {show?.signIn !== false && info?.caps.mode !== "local" ? <SignInSection title={named("Sign-in")} /> : null}
      {show?.devices !== false ? <DevicesSection title={named("Clients: phones and browsers")} /> : null}
      <MachinesSection title={named("Clients: CLIs")} />
      {show?.publicCopies !== false ? <PublicCopiesSection title={named("Public copies")} hosted={!info?.caps.hostedOff} /> : null}
      {show?.notifications !== false ? <NotificationsSection title={named("Notifications")} /> : null}
      {show?.notifications !== false ? <NotificationPrefs /> : null}
      <AccessSection title={named("Access")} />
      {info?.caps.mode === "public" ? <PeopleSection title={named("People")} /> : null}
      <MutedRequestsSection title={named(S.settings.mutedRequests)} />
      <DataSection title={named("Data")} webUrl={serverUrl} role={info?.role} />
      <ServerSection title={named("Server")} info={info} />
    </SettingsErrors>
  );
}
