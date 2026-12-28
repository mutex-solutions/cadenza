import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { grantRemovedMessage, groupGrants, settingsEvent, SettingsStore } from "@cadenza/app-state";
import type { Grant } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { useSourceChanges } from "../sources/useSourceChanges";
import { SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { LiveText } from "../../ui/spoken";

/** Settings → Access → Review all access you gave: everything agents can read beyond the level, each with Remove. */
export function PermissionsSheet(props: { visible: boolean; onClose: () => void; title?: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const store = useMemo(() => new SettingsStore(client), [client]);
  const state = useSyncExternalStore(store.subscribe, store.getState);
  const [error, setError] = useState("");
  // The last removal, with its Undo inside the sheet: a toast would sit behind it.
  const [removed, setRemoved] = useState<{ grant: Grant; title: string; still?: string } | null>(null);
  useEffect(() => {
    if (props.visible) void store.load();
    setRemoved(null);
  }, [store, props.visible]);
  useSourceChanges(settingsEvent, () => {
    if (props.visible) void store.reload();
  });

  async function remove(g: Grant, title: string) {
    setError("");
    try {
      const still = await store.removeGrant(g.id);
      setRemoved({ grant: g, title, still });
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function undo() {
    if (!removed) return;
    setError("");
    try {
      await store.restoreGrant(removed.grant);
      setRemoved(null);
    } catch (e) {
      setError(errorText(e));
    }
  }

  const groups = groupGrants(state.grants, state);
  return (
    <SettingSheet
      visible={props.visible}
      title={props.title ?? "Access you gave"}
      onClose={props.onClose}
      step={state.grants.map((g) => g.id).join()}
      testID="permissions-sheet"
    >
      {props.title ? (
        <Text style={[styles.hint, { color: colors.text2 }]}>
          Lowering your access level doesn't remove access you gave. You can remove it here.
        </Text>
      ) : null}
      {removed ? (
        <View testID="permission-removed" style={[styles.removed, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
          <LiveText style={[styles.removedText, { color: colors.text }]}>{grantRemovedMessage(removed.title, removed.still)}</LiveText>
          <LinkButton label="Undo" accessibilityLabel={`Undo removing ${removed.title}`} onPress={() => void undo()} />
        </View>
      ) : null}
      {state.loaded && !state.error && !groups.length ? (
        <CellGroup>
          <SettingRow title={S.phoneSettings.none} />
        </CellGroup>
      ) : null}
      {groups.map((g) => (
        <View key={g.who}>
          <SettingLabel>{g.who}</SettingLabel>
          <CellGroup>
            {g.rows.map((r) => (
              <Cell
                key={r.grant.id}
                title={r.title}
                sub={r.how}
                right={
                  <LinkButton
                    label="Remove"
                    danger
                    accessibilityLabel={`Remove ${g.who} from ${r.title}`}
                    onPress={() => void remove(r.grant, r.title)}
                  />
                }
              />
            ))}
          </CellGroup>
        </View>
      ))}
      {error || state.error ? <Note tone="error">{error || errorText(state.error)}</Note> : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  removed: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    borderWidth: 1,
    borderRadius: 12,
    paddingVertical: 8,
    paddingHorizontal: 12,
  },
  removedText: { flex: 1, fontFamily: MONO, fontSize: 13.5, lineHeight: 19 },
});
