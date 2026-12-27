import { AccountUsage } from "../../ui/AccountUsage";
import { pictureWords } from "@cadenza/app-state";
import type { ComponentProps } from "react";
import { View, type LayoutChangeEvent } from "react-native";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { KeysRow } from "../keys/KeysRow";
import { AccessSection } from "./AccessSection";
import { AccountEmailSection } from "./AccountEmailSection";
import { HomePassword } from "./HomePassword";
import { DataSection } from "./DataSection";
import { ClientsSection } from "./ClientsSection";
import { SignInSection } from "./SignInSection";
import { MutedRequestsSection } from "./MutedRequestsSection";
import { NotificationPrefs } from "./NotificationPrefs";
import { NotificationsSection } from "./NotificationsSection";
import { PeopleSection } from "./PeopleSection";
import { PicturesSection } from "./PicturesSection";
import { PublicCopiesSection } from "./PublicCopiesSection";
import { ServerSection } from "./ServerSection";
import { SettingsErrors } from "./settingsErrors";
import { useServerInfo } from "./useServerInfo";

/** For a page that opens at its notifications. */
export interface NotificationsPlace {
  titleRef: ComponentProps<typeof NotificationsSection>["titleRef"];
  onLayout: (e: LayoutChangeEvent) => void;
}

/** One signed-in source's sections, only those its user, server and mode can use (all until the server answers). */
export function SourceSettings(props: { name: string; many: boolean; hasClient: boolean; notifications?: NotificationsPlace }) {
  const info = useServerInfo();
  const app = useApp();
  const { client, serverUrl } = app;
  const show = info?.visible;
  const named = (label: string) => (props.many ? `${label} · ${props.name}` : label);
  return (
    <SettingsErrors>
      {props.hasClient ? <AccountEmailSection canChange={info?.caps.mode === "public"} /> : null}
      {show?.signIn !== false && info?.caps.mode !== "local" ? <SignInSection title={named("Sign-in")} /> : null}
      {client && props.hasClient ? (
        <AccountUsage connection={app} title={named("Usage")} publicMode={info?.caps.mode === "public"} admin={!!show?.serverAdmin} />
      ) : null}
      <ClientsSection
        title={named("Clients")}
        source={props.name}
        local={show?.devices !== false}
        signedIn={show?.signIn !== false && info?.caps.mode === "public"}
      />
      {show?.publicCopies !== false ? (
        <PublicCopiesSection
          title={named("Sharing")}
          source={props.name}
          publicMode={info?.caps.mode === "public"}
          hosted={!info?.caps.hostedOff}
        />
      ) : null}
      {/* Always here: without push it says to ask the server's owner, and the server still keeps your choices. */}
      <View testID="source-notifications" onLayout={props.notifications?.onLayout}>
        <NotificationsSection title={named("Notifications")} titleRef={props.notifications?.titleRef} />
      </View>
      <NotificationPrefs />
      <AccessSection title={named("Agent access")} />
      {info ? <KeysRow /> : null}
      {info?.caps.mode === "public" ? <PeopleSection title={named("People")} /> : null}
      <MutedRequestsSection title={named(S.settings.mutedRequests)} />
      <PicturesSection title={named(pictureWords.title)} />
      <DataSection title={named("Data")} webUrl={serverUrl} role={info?.role} />
      {info?.caps.mode === "local" && info.role === "owner" ? <HomePassword title={named("Security")} /> : null}
      <ServerSection title={named("Server")} info={info} />
    </SettingsErrors>
  );
}
