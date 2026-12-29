import { memo, useMemo } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { entryName, partsOfEntry, plainName } from "@cadenza/app-state";
import type { CatalogEntry } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { Sketch } from "./Sketch";
import { useTurn } from "./useTurn";

/** A template or block to start from: a small picture of it filled, its name and what it is for. */
export const TemplateCard = memo(function TemplateCard(props: {
  entry: CatalogEntry;
  wide: boolean;
  /** Another one is called the same. */ alike?: boolean;
  onPick: (e: CatalogEntry) => void;
}) {
  const { entry, wide } = props;
  const { colors } = useTheme();
  const title = entryName(entry);
  const kind = [entry.kind === "block" ? "Block" : "Template", props.alike && entry.source !== "builtin" && entry.name]
    .filter(Boolean)
    .join(" · ");
  const gone = entry.missing === entry.name ? S.templates.addedAgain : `${plainName(entry.missing ?? "")} is missing`;
  const hint = entry.missing ? gone : entry.use_for;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[title, kind, hint].filter(Boolean).join(", ")}
      accessibilityState={{ disabled: !!entry.missing }}
      disabled={!!entry.missing}
      onPress={() => props.onPick(entry)}
      style={({ pressed }) => [
        styles.card,
        {
          width: wide ? "100%" : "48.5%",
          borderColor: colors.line,
          backgroundColor: pressed ? colors.surface : colors.sheet,
          opacity: entry.missing ? 0.5 : 1,
        },
      ]}
    >
      <Picture entry={entry} />
      <View style={styles.words}>
        <Title style={[styles.title, { color: colors.text }]}>{title}</Title>
        <Text style={[styles.small, { color: colors.muted }]}>{kind}</Text>
        {hint ? (
          <Text numberOfLines={entry.missing || wide ? undefined : 3} style={[styles.small, styles.hint, { color: colors.text2 }]}>
            {hint}
          </Text>
        ) : null}
      </View>
    </Pressable>
  );
});

/** Its place is there from the start, so nothing moves when it is drawn. The card's words say what it shows. */
function Picture({ entry }: { entry: CatalogEntry }) {
  const { colors } = useTheme();
  const drawn = useTurn();
  return (
    <View
      testID={`picture-${entry.kind}-${entry.name}`}
      style={[styles.picture, { backgroundColor: colors.sheet2, borderColor: colors.line }]}
      pointerEvents="none"
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {drawn ? <Drawn entry={entry} /> : null}
    </View>
  );
}

function Drawn({ entry }: { entry: CatalogEntry }) {
  const parts = useMemo(() => partsOfEntry(entry), [entry]);
  return <Sketch parts={parts} />;
}

const styles = StyleSheet.create({
  card: { borderWidth: 1, borderRadius: 14, overflow: "hidden" },
  picture: { height: 112, overflow: "hidden", borderBottomWidth: 1, paddingHorizontal: 10, paddingTop: 9 },
  words: { padding: 10 },
  title: { fontFamily: MONO, fontSize: 14, lineHeight: 20, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12, lineHeight: 17 },
  hint: { marginTop: 4 },
});
