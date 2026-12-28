import * as Clipboard from "expo-clipboard";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { openPrivacyPolicy } from "../../lib/privacy";
import { appDetails, appVersion } from "../../native/appVersion";
import { CellGroup } from "../../ui/CellGroup";
import { Gap, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";

const W = S.phoneSettings;

/** Settings → About: the version, which a press copies with what a bug report needs, and who made it. */
export function AboutPage() {
  const { nav, toast } = useShell();
  return (
    <SettingPage title={W.about} onBack={() => nav({ type: "pop" })} testID="about-page">
      <CellGroup>
        <SettingRow
          title={W.version}
          value={appVersion()}
          label={`${W.copyVersion}, ${appVersion()}`}
          onPress={() => void Clipboard.setStringAsync(`Cadenza ${appDetails()}`).then(() => toast(S.toast.copied))}
          testID="app-version"
        />
        <SettingRow title={W.madeBy} value="Mutex Solutions" />
        <SettingRow title={W.licence} value="Apache 2.0" />
      </CellGroup>
      <Gap />
      <CellGroup>
        <SettingRow title={W.licences} chevron onPress={() => nav({ type: "push", screen: { name: "licences" } })} testID="licences" />
        <SettingRow title={S.privacyPolicy} out onPress={openPrivacyPolicy} testID="privacy-policy" />
        <SettingRow title={W.welcome} chevron onPress={() => nav({ type: "push", screen: { name: "welcome" } })} testID="show-welcome" />
      </CellGroup>
    </SettingPage>
  );
}
