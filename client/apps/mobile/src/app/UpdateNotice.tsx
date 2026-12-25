import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../theme";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { useSpokenOnIOS } from "../ui/spoken";
import { Text } from "../ui/Text";

/** A source's server needs a newer app than this one: what to do about it, until dismissed. The app stays usable. */
export function UpdateNotice(props: { sourceName: string; onDismiss: () => void }) {
  const { colors } = useTheme();
  useSpokenOnIOS(`${S.app.update}. ${S.app.updateNote(props.sourceName)}`);
  return (
    <View testID="update-notice" style={[styles.box, { backgroundColor: colors.accentSoft }]}>
      <Icon name="info" size={18} color={colors.accentInk} />
      <View accessibilityLiveRegion="polite" style={styles.words}>
        <Text style={[styles.title, { color: colors.accentInk }]}>{S.app.update}</Text>
        <Text style={[styles.note, { color: colors.text2 }]}>{S.app.updateNote(props.sourceName)}</Text>
      </View>
      <IconButton icon="close" label={S.app.dismissUpdate} onPress={props.onDismiss} testID="dismiss-update" />
    </View>
  );
}

const styles = StyleSheet.create({
  box: { flexDirection: "row", alignItems: "center", gap: 10, paddingLeft: 16, paddingRight: 8, paddingVertical: 8 },
  words: { flex: 1, gap: 2 },
  title: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
