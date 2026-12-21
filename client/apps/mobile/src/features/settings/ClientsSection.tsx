import { View } from "react-native";
import { SectionLabel } from "../../ui/SectionLabel";
import { DevicesSection } from "./DevicesSection";
import { MachinesSection } from "./MachinesSection";
import { SignedInDevices } from "./SignedInDevices";

/**
 * Settings → Clients: what has access to one source, grouped Phones, Browsers and CLIs. A Local source lists every
 * approved phone and browser; a Public one lists those signed in to your account.
 */
export function ClientsSection(props: { title: string; source: string; local: boolean; signedIn: boolean }) {
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      {props.local ? <DevicesSection /> : null}
      {props.signedIn ? <SignedInDevices /> : null}
      <MachinesSection source={props.source} />
    </View>
  );
}
