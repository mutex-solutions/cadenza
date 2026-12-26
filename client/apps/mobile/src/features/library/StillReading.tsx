import { StyleSheet } from "react-native";
import { stillReading, type SourcesLibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";

/** Says during a search that a source shown still reads older artifacts, so text in them may be missing. */
export function StillReading({ state }: { state: SourcesLibraryState }) {
  const { colors } = useTheme();
  const views = state.libs.map((l) => l.view);
  if (!stillReading(state.filter.q, views)) return null;
  return <LiveText style={[styles.line, { color: colors.muted }]}>{S.library.stillReading}</LiveText>;
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, paddingHorizontal: 16, paddingTop: 12 },
});
