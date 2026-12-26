import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { noteWords, oldDraftLine } from "@cadenza/app-state";
import type { SessionState } from "../../lib/notes/sessionState";
import { useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import { useSpokenOnIOS } from "../../ui/spoken";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { SANS } from "../../theme";

/** What a note says above its text: an earlier draft to decide on, lines both changed, and the first-time notice. */
export function NoteStrips(props: {
  state: SessionState;
  busy: boolean;
  onShowVersion: (version: number) => void;
  onDismissStrip: () => void;
  onUseOld: () => void;
  onDiscardOld: () => void;
  /** Set while the notice about access level Everything has to be shown. */
  notice?: { onOnlyYou: () => void; onOk: () => void };
}) {
  const { colors } = useTheme();
  const { strip, old } = props.state;
  const [showing, setShowing] = useState(false);
  // Use this text moves into the place of Show.
  const opening = useOpeningTap(showing);
  useSpokenOnIOS(old ? oldDraftLine(old.updatedAt) : (strip?.text ?? (props.notice ? noteWords.everything : "")));
  if (!strip && !old && !props.notice) return null;
  return (
    <View accessibilityLiveRegion="polite" style={[styles.strips, { borderBottomColor: colors.line }]}>
      {old ? (
        <View testID="note-old">
          <Note tone="strong">{oldDraftLine(old.updatedAt)}</Note>
          {showing ? (
            <ScrollView style={[styles.old, { borderColor: colors.line }]}>
              <Text testID="note-old-text" style={[styles.oldText, { color: colors.text }]}>
                {[old.text.title, old.text.body].filter(Boolean).join("\n")}
              </Text>
            </ScrollView>
          ) : null}
          <View style={styles.row} {...opening}>
            {showing ? null : <LinkButton label={noteWords.show} onPress={() => setShowing(true)} />}
            <LinkButton label={noteWords.useOld} disabled={props.busy} onPress={props.onUseOld} />
            <LinkButton label={noteWords.discardOld} danger disabled={props.busy} onPress={props.onDiscardOld} />
          </View>
        </View>
      ) : null}
      {strip ? (
        <View testID="note-strip">
          <Note tone="strong">{strip.text}</Note>
          <View style={styles.row}>
            {strip.action ? <LinkButton label={strip.action} onPress={() => props.onShowVersion(strip.version ?? 0)} /> : null}
            <LinkButton label="OK" onPress={props.onDismissStrip} />
          </View>
        </View>
      ) : null}
      {props.notice ? (
        <View testID="note-notice">
          <Note tone="strong">{noteWords.everything}</Note>
          <View style={styles.row}>
            <LinkButton label={noteWords.makeOnlyYou} onPress={props.notice.onOnlyYou} />
            <LinkButton label="OK" onPress={props.notice.onOk} />
          </View>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  strips: { paddingHorizontal: 12, paddingBottom: 8, gap: 4, borderBottomWidth: StyleSheet.hairlineWidth },
  old: { maxHeight: 160, borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, marginTop: 6 },
  oldText: { fontFamily: SANS, fontSize: 15, lineHeight: 22, padding: 10 },
  row: { flexDirection: "row", flexWrap: "wrap", columnGap: 20, paddingHorizontal: 2 },
});
