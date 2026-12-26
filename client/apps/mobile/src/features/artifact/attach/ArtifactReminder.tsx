// The removable rows already name the artifacts. Keep the reminder short enough to fit above Send.
import { StyleSheet } from "react-native";
import { attachArtifactWords, keptArtifacts } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LiveText } from "../../../ui/spoken";

export function ArtifactReminder({ artifacts }: { artifacts: string }) {
  const { colors } = useTheme();
  const list = keptArtifacts({ artifacts });
  return list.length ? (
    <LiveText testID="artifacts-read" style={[styles.hint, { color: colors.text2 }]}>
      {attachArtifactWords.reads(list, "that computer")}
    </LiveText>
  ) : null;
}

const styles = StyleSheet.create({ hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 } });
