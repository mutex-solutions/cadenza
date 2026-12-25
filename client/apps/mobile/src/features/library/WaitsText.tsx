import { waitingWords, type Waits } from "@cadenza/app-state";
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** What waits as one sentence, for a heading's label. */
export function waitsLabel(waits: Waits): string {
  const { text, need } = waitingWords(waits);
  return [text, need].filter(Boolean).join(" · ");
}

/** "12 artifacts · 3 unread · 2 need you", with what needs you in the accent colour. It wraps: a number is never cut off. */
export function WaitsText(props: { waits: Waits }) {
  const { colors } = useTheme();
  const { text, need } = waitingWords(props.waits);
  if (!text && !need) return null;
  return (
    <Text style={[styles.text, { color: colors.muted }]}>
      {text}
      {text && need ? " · " : ""}
      {need ? <Text style={[styles.need, { color: colors.accentInk }]}>{need}</Text> : null}
    </Text>
  );
}

const styles = StyleSheet.create({
  text: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  need: { fontWeight: "600" },
});
