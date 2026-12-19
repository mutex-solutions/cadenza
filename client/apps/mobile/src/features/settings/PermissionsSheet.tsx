import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { grantRemovedMessage, groupGrants, levelTitle, SettingsStore } from "@cadenza/app-state";
import type { Grant } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";

/**
 * Settings → Access → Review all permissions (the mock's `permAllSheet`):
 * everything agents can read beyond the level, grouped by machine or
 * session, each with Remove and Undo.
 */
export function PermissionsSheet(props: { visible: boolean; onClose: () => void; title?: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const store = useMemo(() => new SettingsStore(client), [client]);
  const state = useSyncExternalStore(store.subscribe, store.getState);
  const [error, setError] = useState("");
  useEffect(() => {
    if (props.visible) void store.load();
  }, [store, props.visible]);

  async function remove(g: Grant, title: string) {
    setError("");
    try {
      await store.removeGrant(g.id);
      toast(grantRemovedMessage(title), () => void store.restoreGrant(g).catch((e: unknown) => toast(errorText(e))));
    } catch (e) {
      setError(errorText(e));
    }
  }

  const groups = groupGrants(state.grants, state);
  return (
    <Sheet visible={props.visible} title={props.title ?? "All permissions"} onClose={props.onClose} testID="permissions-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>
        {props.title
          ? "Narrowing the level keeps permissions you gave. Remove one to stop it."
          : `Everything agents can read beyond the level (${levelTitle(state.level)}), because you allowed it.`}
      </Text>
      {state.loaded && !groups.length ? <Text style={[styles.hint, { color: colors.muted }]}>Nothing beyond the level.</Text> : null}
      {groups.map((g) => (
        <View key={g.who}>
          <SectionLabel inSheet>{g.who}</SectionLabel>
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
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
