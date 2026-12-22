import { useState } from "react";
import { Image, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { rowThumb, type RowItem } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";

/** A row's thumbnail (56×44): its first image, a file's type, or a few lines of "text". Decoration only. */
export function Thumb(props: { item: LibraryItem }) {
  const { colors } = useTheme();
  // A picture's link runs out and a saved row may be read offline: then the row shows the file's type instead.
  const [failed, setFailed] = useState<string>();
  const t = rowThumb(props.item as RowItem, failed);
  const label = t.kind === "ext" ? t.label : "";
  const canvas = t.kind === "canvas";
  return (
    <View
      style={[styles.thumb, { backgroundColor: colors.sheet2, borderColor: colors.line }]}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {t.kind === "image" ? (
        <Image
          testID="row-thumb-image"
          source={{ uri: t.url }}
          style={StyleSheet.absoluteFill}
          resizeMode="cover"
          onError={() => setFailed(t.url)}
        />
      ) : t.kind === "bars" ? (
        <View style={styles.bars}>
          {[0.45, 0.8, 0.6, 1, 0.7].map((h, i) => (
            <View key={i} style={[styles.bar, { height: `${h * 100}%`, backgroundColor: i === 3 ? colors.accent : colors.lineStrong }]} />
          ))}
        </View>
      ) : label ? (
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
  bars: { position: "absolute", left: 9, right: 9, top: 9, bottom: 8, flexDirection: "row", alignItems: "flex-end", gap: 4 },
  bar: { flex: 1, borderRadius: 1.5 },
  ext: { fontFamily: MONO, fontSize: 12, fontWeight: "700" },
  lines: { position: "absolute", top: 7, left: 7, right: 7, gap: 4 },
  line: { height: 3, borderRadius: 2 },
  dark: { height: 4 },
  block: { height: 8, borderRadius: 2, width: "70%" },
});
