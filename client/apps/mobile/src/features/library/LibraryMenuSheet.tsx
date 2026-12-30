import { sourceHint } from "@cadenza/app-state";
import { StyleSheet } from "react-native";
import { S } from "@cadenza/strings";
import { CellGroup } from "../../ui/CellGroup";
import { ServerDot } from "../../ui/ServerDot";
import { SettingRow } from "../../ui/SettingRow";
import { Sheet } from "../../ui/Sheet";
import { NotificationsRow } from "../settings/NotificationsRow";

const W = S.phoneSettings;

/** The library's ⋯ menu: the sources, each leading to its page, and the ways to what isn't in the library. */
export function LibraryMenuSheet(props: {
  visible: boolean;
  onClose: () => void;
  sources: { id: string; name: string; url?: string; signedIn: boolean }[];
  onSource: (id: string) => void;
  onAddSource: () => void;
  onPair?: () => void;
  /** Absent while no source is signed in: none can send any. */
  onNotifications?: () => void;
  onSettings: () => void;
  /** Shows only what you archived. */
  onArchived?: () => void;
}) {
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <Sheet plain visible={props.visible} title="Cadenza" onClose={props.onClose} testID="library-menu">
      <CellGroup testID="menu-sources">
        {props.sources.map((x) => (
          <SettingRow
            key={x.id}
            left={<ServerDot on={x.signedIn} />}
            title={x.name}
            hint={sourceHint(props.sources, x)}
            value={x.signedIn ? undefined : W.signedOut}
            chevron
            onPress={run(() => props.onSource(x.id))}
            testID={`menu-source-${x.id}`}
          />
        ))}
        <SettingRow icon="plus" tone="add" title={W.addServer} chevron onPress={run(props.onAddSource)} testID="menu-add" />
      </CellGroup>
      <CellGroup style={styles.second}>
        {props.onPair ? <SettingRow icon="plus" title={W.pairCli} chevron onPress={run(props.onPair)} testID="menu-pair" /> : null}
        {props.onNotifications ? <NotificationsRow onPress={run(props.onNotifications)} testID="menu-notifications" /> : null}
        {props.onArchived ? <SettingRow icon="funnel" title="Archived" onPress={run(props.onArchived)} testID="menu-archived" /> : null}
        <SettingRow icon="gear" title={W.title} chevron onPress={run(props.onSettings)} testID="menu-settings" />
      </CellGroup>
    </Sheet>
  );
}

/** The sheet's own gap and this make the 18 that stand between groups on a page. */
const styles = StyleSheet.create({ second: { marginTop: 6 } });
