import { useEffect } from "react";
import { AccessibilityInfo, Pressable, StyleSheet, View } from "react-native";
import { fileKind } from "@cadenza/app-state";
import type { UploadItem } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { notRead } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { fileLine, type PendingFile } from "./uploads";

/** One row of the sheet: a file, why it can't go (if so), and how far it got. */
export interface Row {
  key: number;
  file: PendingFile;
  photo?: UploadItem;
  problem: string | null;
  /** The source that refused it, when the problem is that source's answer: another source may take the file. */
  refusedBy?: string;
  state: "waiting" | "uploading" | "done";
  /** Where the file went and what the source stored it as: a second Done does not send it again. */
  sent?: { to: string; refs: FileRef[] };
}

/** The mark in a file's tile, e.g. PDF: the word its line says, cut to fit. */
const markOf = (file: PendingFile) => fileKind(file).toUpperCase().slice(0, 4);

/** What is said by itself when a file's turn comes and ends: the bar and the check are only drawn. */
function news({ file, state, problem, refusedBy }: Row): string {
  if (problem) return refusedBy ? `${file.name}. ${problem}` : "";
  return state === "waiting" ? "" : `${file.name} ${state === "done" ? "uploaded" : "is uploading"}`;
}

/** One file of the upload sheet, read as one: its name, its type and size or what is wrong with it, and how far it got. */
export function UploadRow(props: { row: Row; busy: boolean; onRemove: () => void }) {
  const { colors } = useTheme();
  const { row: r, busy } = props;
  const said = news(r);
  useEffect(() => {
    if (said) AccessibilityInfo.announceForAccessibilityWithOptions(said, { queue: true });
  }, [said]);
  const line = r.problem ?? fileLine(r.file);
  return (
    <View style={[styles.up, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
      <View
        {...notRead}
        style={[
          styles.xt,
          r.problem
            ? { backgroundColor: colors.dangerSoft, borderColor: colors.dangerSoft }
            : { backgroundColor: colors.sheet, borderColor: colors.lineStrong },
        ]}
      >
        <Text style={[styles.xtText, { color: r.problem ? colors.danger : colors.text2 }]}>{markOf(r.file)}</Text>
      </View>
      <View style={styles.tx} accessible accessibilityLabel={r.problem || !said ? `${r.file.name}, ${line}` : `${said}, ${line}`}>
        <Text style={[styles.name, { color: colors.text }]}>{r.file.name}</Text>
        <Text style={[styles.small, { color: r.problem ? colors.danger : colors.muted }]}>{line}</Text>
        {!r.problem && busy && r.state !== "done" ? (
          <View style={[styles.bar, { backgroundColor: colors.surface }]}>
            <View
              testID={r.state === "uploading" ? "upload-progress" : undefined}
              style={[styles.barFill, { backgroundColor: colors.accent, width: r.state === "uploading" ? "50%" : "0%" }]}
            />
          </View>
        ) : null}
      </View>
      {r.state === "done" && !r.problem ? (
        <View {...notRead} testID="upload-uploaded" style={[styles.ok, { backgroundColor: colors.good }]}>
          <Icon name="check" size={14} color={colors.bg} strokeWidth={2.8} />
        </View>
      ) : null}
      {!busy ? (
        <Pressable accessibilityRole="button" accessibilityLabel={`Remove ${r.file.name}`} onPress={props.onRemove} style={styles.remove}>
          <Icon name="close" size={18} color={r.problem ? colors.danger : colors.muted} />
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  up: { flexDirection: "row", alignItems: "center", gap: 12, paddingVertical: 10, paddingHorizontal: 12, borderRadius: 12, borderWidth: 1 },
  xt: {
    minWidth: 38,
    minHeight: 44,
    paddingHorizontal: 3,
    borderRadius: 6,
    borderWidth: 1.5,
    alignItems: "center",
    justifyContent: "flex-end",
    paddingBottom: 6,
  },
  xtText: { fontFamily: MONO, fontSize: 10, fontWeight: "600" },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14.5, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5 },
  bar: { height: 3, borderRadius: 2, overflow: "hidden", marginTop: 4 },
  barFill: { height: "100%" },
  ok: { width: 24, height: 24, borderRadius: 12, alignItems: "center", justifyContent: "center" },
  remove: { width: 44, height: 44, marginRight: -8, alignItems: "center", justifyContent: "center" },
});
