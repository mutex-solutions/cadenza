import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { SettingRow } from "../../ui/SettingRow";
import { useKeyScreens } from "./useKeyScreens";

/** The way in from a source's settings. Null where the source offers no keys: a group draws no line for what isn't there. */
export function useKeysRow() {
  const { client, sourceId, serverUrl } = useApp();
  const { nav } = useShell();
  const { screens } = useKeyScreens(client, serverUrl);
  if (!screens) return null;
  const open = () => nav({ type: "push", screen: { name: "agent-keys", source: sourceId, client } });
  return <SettingRow title={screens.title} chevron onPress={open} testID="row-keys" />;
}
