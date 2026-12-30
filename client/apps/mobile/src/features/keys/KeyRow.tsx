import { Pressable, StyleSheet, View } from "react-native";
import type { KeyRowFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";
import { Meter } from "./KeyClock";

const ICONS: Record<KeyRowFace["icon"], IconName> = { time: "clock", command: "command", site: "globe", computer: "computer" };

/** A request in a list. onStop: this list has Stop in the row itself. */
export function KeyRow(props: { face: KeyRowFace; onOpen: () => void; onStop?: () => void; stopping?: boolean }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const { face, onStop } = props;
  const time = face.icon === "time";
  return (
    <View testID={`key-row-${face.id}`} style={styles.row}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${face.title.text}, ${face.about}, ${face.end}`}
        onPress={props.onOpen}
        style={({ pressed }) => [styles.open, { opacity: pressed ? 0.6 : 1 }]}
      >
        {large ? null : (
          <View style={[styles.icon, { backgroundColor: time ? colors.accentSoft : colors.surface }]}>
            <Icon name={ICONS[face.icon]} size={18} color={time ? colors.accentInk : colors.text2} />
          </View>
        )}
        <View style={styles.words}>
          <Text style={[styles.title, { color: colors.text }]}>{face.title.text}</Text>
          {/* An address is never cut: its end is what tells it from another. */}
          <Text numberOfLines={large || face.title.before ? undefined : 2} style={[styles.small, { color: colors.text2 }]}>
            {face.about}
          </Text>
          {onStop && face.share !== undefined ? <Meter share={face.share} /> : null}
          <Text style={[styles.small, face.hot && styles.hot, { color: face.hot ? colors.accentInk : colors.muted }]}>{face.end}</Text>
        </View>
      </Pressable>
      {onStop && face.stop ? (
        <Button title={agentKeys.receipt.stop} accessibilityLabel={face.stopLabel} size="small" onPress={onStop} busy={props.stopping} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { paddingHorizontal: 14, paddingBottom: 12, gap: 8 },
  open: { flexDirection: "row", gap: 12, paddingTop: 12 },
  icon: { width: 36, height: 36, borderRadius: 8, alignItems: "center", justifyContent: "center" },
  words: { flex: 1, gap: 2 },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 21, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  hot: { fontWeight: "600" },
});
