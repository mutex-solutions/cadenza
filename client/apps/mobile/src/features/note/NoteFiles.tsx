import { StyleSheet, View } from "react-native";
import type { FileRef } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { useOpeningTap } from "../../ui/useOpeningTap";

/**
 * The files of a note, each with Remove, and how many are still on their way. In one line (`oneLine`) while the text needs
 * the room: Show puts the keyboard away, and the list is back.
 */
export function NoteFiles(props: {
  files: FileRef[];
  attaching: number;
  readOnly: boolean;
  setFiles: (files: FileRef[]) => void;
  oneLine?: boolean;
  /** The last files picked were not all added; the message above the text says why. */
  failed: boolean;
  onShow: () => void;
}) {
  const { files, attaching, readOnly, setFiles } = props;
  const { colors } = useTheme();
  // The list comes where the one line was, and Remove under a finger that pressed Show.
  const opening = useOpeningTap(props.oneLine);
  if (!files.length && !attaching) return null;
  if (props.oneLine) {
    return (
      <View {...opening} style={[styles.line, { borderTopColor: colors.line }]}>
        <Text testID="note-files-line" numberOfLines={1} style={[styles.metaText, styles.lineText, { color: colors.muted }]}>
          {S.noteFiles.line(files.length, attaching, props.failed)}
        </Text>
        <LinkButton label={S.noteFiles.show} accessibilityLabel={S.noteFiles.showLabel(files.length)} onPress={props.onShow} />
      </View>
    );
  }
  return (
    <View {...opening} style={[styles.files, { borderTopColor: colors.line }]}>
      {files.map((f) => (
        <View key={`${f.sha256} ${f.name}`} style={[styles.file, { borderColor: colors.line, backgroundColor: colors.sheet2 }]}>
          <Text numberOfLines={1} style={[styles.fileName, { color: colors.text }]}>
            {f.name}
          </Text>
          <LinkButton
            label="Remove"
            accessibilityLabel={`Remove ${f.name}`}
            disabled={readOnly}
            onPress={() => setFiles(files.filter((x) => x !== f))}
          />
        </View>
      ))}
      {attaching ? <Text style={[styles.metaText, { color: colors.muted }]}>{S.noteFiles.uploading(attaching)}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  metaText: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  files: { paddingHorizontal: 12, paddingVertical: 6, gap: 6, borderTopWidth: StyleSheet.hairlineWidth },
  line: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 12, borderTopWidth: StyleSheet.hairlineWidth },
  lineText: { flex: 1 },
  file: { flexDirection: "row", alignItems: "center", gap: 8, borderWidth: 1, borderRadius: 10, paddingHorizontal: 10, minHeight: 40 },
  fileName: { flex: 1, fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
