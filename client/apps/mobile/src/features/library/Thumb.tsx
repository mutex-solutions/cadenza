import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { thumbLabel } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";

/**
 * A row's thumbnail (the mock's `.thumb`, 56×44): an upload shows its file
 * type, a post or canvas a few lines of "text". Decoration only.
 */
export function Thumb(props: { item: LibraryItem }) {
  const { colors } = useTheme();
  const label = thumbLabel(props.item);
  const canvas = props.item.kind === "canvas";
  return (
    <View
      style={[styles.thumb, { backgroundColor: colors.sheet2, borderColor: colors.line }]}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {label ? (
        <Text style={[styles.ext, { color: colors.text2 }]} numberOfLines={1}>
          {label}
        </Text>
      ) : (
        <View style={styles.lines}>
          <View style={[styles.line, styles.dark, { width: "62%", backgroundColor: colors.text2 }]} />
          <View style={[styles.line, { backgroundColor: colors.lineStrong }]} />
          <View style={[styles.line, { width: "84%", backgroundColor: colors.lineStrong }]} />
          {canvas ? (
            <View style={[styles.block, { backgroundColor: colors.lineStrong }]} />
          ) : (
            <View style={[styles.line, { width: "70%", backgroundColor: colors.lineStrong }]} />
          )}
          <View style={[styles.line, styles.dark, { width: "40%", marginTop: 3, backgroundColor: colors.text2 }]} />
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  thumb: { width: 56, height: 44, borderRadius: 6, borderWidth: 1, overflow: "hidden", alignItems: "center", justifyContent: "center" },
  ext: { fontFamily: MONO, fontSize: 12, fontWeight: "700" },
  lines: { position: "absolute", top: 7, left: 7, right: 7, gap: 4 },
  line: { height: 3, borderRadius: 2 },
  dark: { height: 4 },
  block: { height: 8, borderRadius: 2, width: "70%" },
});
