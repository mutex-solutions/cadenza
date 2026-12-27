import { type ReactNode, useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { attachNote, attachWords, isVideoFile, spokenFiles, whyFailed } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";
import { AttachButton } from "./AttachButton";
import { AttachSheet } from "./AttachSheet";
import { FileBox } from "./FileBox";
import type { Attached } from "./useAttached";

/** Attach, and the files attached so far. needsWords: the files can't go alone. said: what the form says went wrong. */
export function AttachRow({
  attached,
  off,
  needsWords,
  said,
  children,
}: {
  children?: ReactNode;
  attached: Attached;
  off: boolean;
  needsWords: boolean;
  said?: string;
}) {
  const { colors } = useTheme();
  const { files, refused } = attached;
  const note = attachNote(files, needsWords);
  const [open, setOpen] = useState(false);
  /** The lost file that Add again is about. */
  const [instead, setInstead] = useState<string>();
  const show = (lost?: string) => {
    setInstead(lost);
    setOpen(true);
  };
  // What was up before the row was there is no news.
  const was = useRef(spokenFiles(files));
  const spoken = spokenFiles(files);
  const quiet = spoken === was.current;
  useEffect(() => {
    if (!quiet) was.current = "";
  }, [quiet]);
  return (
    <View style={styles.box}>
      {files.length ? (
        <View accessibilityLabel={attachWords.list} style={styles.files}>
          {files.map((f) => (
            <FileBox key={f.id} file={f} attached={attached} off={off} onAddAgain={() => show(f.id)} />
          ))}
        </View>
      ) : null}
      <View style={styles.row}>
        <AttachButton
          testID="attach"
          icon="clip"
          label={attachWords.clip(files.length)}
          count={files.length}
          off={off}
          onPress={() => void attached.pick("files")}
        />
        <AttachButton icon="image" label={attachWords.library} off={off} onPress={() => show()} />
        {children}
        {note ? <Text style={[styles.hint, styles.note, { color: colors.mutedOnFill }]}>{note}</Text> : null}
      </View>
      {refused.map((why) => (
        <LiveText key={why} accessibilityRole="alert" style={[styles.hint, { color: colors.danger }]}>
          {why}
        </LiveText>
      ))}
      {whyFailed(files, said).map((why) => (
        <Text key={why} style={[styles.hint, { color: colors.danger }]}>
          {why}
        </Text>
      ))}
      {files.some(isVideoFile) ? <Text style={[styles.hint, { color: colors.mutedOnFill }]}>{attachWords.videos}</Text> : null}
      {spoken ? (
        <LiveText quiet={quiet} testID="attach-spoken" style={styles.spoken}>
          {spoken}
        </LiveText>
      ) : null}
      <AttachSheet visible={open} replace={!!instead} onClose={() => setOpen(false)} onPick={(from) => attached.pick(from, instead)} />
    </View>
  );
}

const styles = StyleSheet.create({
  box: { gap: 8 },
  files: { gap: 6 },
  row: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", gap: 4 },
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  // Beside the button, so that its changing words move nothing; below it when the text is large.
  note: { flexGrow: 1, flexShrink: 1, flexBasis: 140 },
  // For a screen reader: each file says the same where it is.
  spoken: { fontFamily: MONO, position: "absolute", width: 1, height: 1, opacity: 0.01, overflow: "hidden" },
});
