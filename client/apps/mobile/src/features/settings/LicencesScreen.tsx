import { useEffect, useMemo, useState } from "react";
import { FlatList, StyleSheet, View } from "react-native";
import { licenceParts } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { textPieces } from "../../lib/textPieces";
import { licencesText } from "../../native/licences";
import { MONO, SANS, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { ScreenBar } from "./ScreenBar";

/** The licences of the software and fonts in the app, read from the app itself when the screen opens. */
export function LicencesScreen() {
  const { colors } = useTheme();
  const { nav } = useShell();
  const heading = useTitleFocus("Open-source licences");
  const [text, setText] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    licencesText().then(setText, () => setFailed(true));
  }, []);
  const pieces = useMemo(
    () => licenceParts(text).flatMap((part, n) => textPieces(part).map((piece, i) => ({ piece, starts: n > 0 && i === 0 }))),
    [text],
  );
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title="" backLabel="Settings" onBack={() => nav({ type: "pop" })} />
      <FlatList
        testID="licences"
        data={pieces}
        keyExtractor={(_, i) => String(i)}
        renderItem={({ item }) => (
          <Text
            selectable
            style={[styles.text, { color: colors.text2 }, item.starts ? [styles.starts, { borderTopColor: colors.line }] : null]}
          >
            {item.piece}
          </Text>
        )}
        contentContainerStyle={styles.wrap}
        ListHeaderComponent={
          <View style={styles.head}>
            <Text ref={heading} accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
              Open-source licences
            </Text>
          </View>
        }
        ListEmptyComponent={
          failed ? (
            <LiveText style={[styles.text, { color: colors.danger }]}>
              The licences could not be read from the app. Go back and open them again.
            </LiveText>
          ) : (
            <Text style={[styles.text, { color: colors.muted }]}>Loading…</Text>
          )
        }
      />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingHorizontal: 16, paddingBottom: 48, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  head: { marginBottom: 16 },
  h1: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 4 },
  starts: { borderTopWidth: 1, marginTop: 20, paddingTop: 20 },
  text: { fontFamily: SANS, fontSize: 13, lineHeight: 20 },
});
