import { StyleSheet, View } from "react-native";
import type { FileRef } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";

/** The files of a note, each with Remove, and how many are still on their way. */
export function NoteFiles(props: { files: FileRef[]; attaching: number; readOnly: boolean; setFiles: (files: FileRef[]) => void }) {
  const { files, attaching, readOnly, setFiles } = props;
  const { colors } = useTheme();
  return (
    <View style={[styles.files, { borderTopColor: colors.line }]}>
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
      {attaching ? <Text style={[styles.metaText, { color: colors.muted }]}>Uploading {attaching}…</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  metaText: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  files: { paddingHorizontal: 12, paddingVertical: 6, gap: 6, borderTopWidth: StyleSheet.hairlineWidth },
  file: { flexDirection: "row", alignItems: "center", gap: 8, borderWidth: 1, borderRadius: 10, paddingLeft: 10, minHeight: 40 },
  fileName: { flex: 1, fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
