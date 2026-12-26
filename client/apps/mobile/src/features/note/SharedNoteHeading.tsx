// A shared title belongs to the owner. Even expanded, it must leave room to read and copy the note.
import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { topLine, type NoteOwner } from "@cadenza/app-state";
import { MONO, SANS, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function SharedNoteHeading(props: { owner: NoteOwner; closed: boolean; title: string; source?: string }) {
  const { colors } = useTheme();
  const [whole, setWhole] = useState(false);
  const { whose, may } = topLine({ owner: props.owner, role: "edit" });
  return (
    <ScrollView testID="note-heading" style={styles.heading}>
      <View style={styles.meta}>
        {props.source ? <Text style={[styles.words, { color: colors.muted }]}>In {props.source} ·</Text> : null}
        <Text testID="note-whose" style={[styles.words, { color: colors.muted }]}>
          {props.closed ? whose : `${whose} · ${may}`}
        </Text>
      </View>
      <Text
        accessibilityRole="header"
        accessibilityState={{ expanded: whole }}
        accessibilityHint={whole ? "Collapse title" : "Show full title"}
        numberOfLines={whole ? undefined : 2}
        onPress={() => setWhole(!whole)}
        style={[styles.title, { color: colors.text }]}
      >
        {props.title}
      </Text>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  heading: { flexGrow: 0, maxHeight: "30%" },
  meta: {
    width: "100%",
    maxWidth: 720,
    alignSelf: "center",
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    gap: 6,
    paddingHorizontal: 20,
    minHeight: 32,
  },
  words: { flexShrink: 1, fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  title: {
    width: "100%",
    maxWidth: 720,
    alignSelf: "center",
    fontFamily: SANS,
    fontSize: 22,
    lineHeight: 28,
    fontWeight: "700",
    paddingHorizontal: 20,
    paddingVertical: 6,
  },
});
