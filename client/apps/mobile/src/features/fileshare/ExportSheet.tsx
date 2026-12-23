import { useEffect, useState } from "react";
import { Platform, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import type { ExportFileOutput } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { downloadToShare, shareFile } from "../../native/shareFile";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/**
 * The exported file's name: the title as a slug, ".cadenza".
 * @internal Exported for its tests.
 */
export function cadenzaFileName(title: string): string {
  const slug =
    title
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 40) || "artifact";
  return `${slug}.cadenza`;
}

/** ⋯ → Export as a file: one signed, read-only .cadenza file of the version shown (the latest when none is given), through the share sheet. */
export function ExportSheet(props: { id: string | null; title: string; version?: number; onClose: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const [out, setOut] = useState<ExportFileOutput | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setOut(null);
    setError("");
  }, [props.id, props.version]);

  async function save() {
    if (!props.id) return;
    const name = cadenzaFileName(props.title);
    setBusy(true);
    setError("");
    let uri: string;
    try {
      const made =
        out ?? (await client.call("artifact-export", { params: { id: props.id }, body: props.version ? { version: props.version } : {} }));
      setOut(made);
      uri = await downloadToShare(made.url, name);
    } catch (e) {
      setError(errorText(e));
      return;
    } finally {
      setBusy(false);
    }
    // Busy ends before the share sheet opens: the file is ready, and the share sheet stays up as long as you like.
    shareFile(uri, name).catch((e: unknown) => setError(errorText(e)));
  }

  return (
    <Sheet visible={props.id !== null} title="Export as a file" onClose={props.onClose} testID="export-sheet">
      <View style={[styles.att, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
        <Text style={[styles.xt, { color: colors.text2, borderColor: colors.lineStrong }]}>CDZ</Text>
        <View style={styles.tx}>
          <Text numberOfLines={1} style={[styles.name, { color: colors.text }]}>
            {cadenzaFileName(props.title)}
          </Text>
          <Text style={[styles.small, { color: colors.muted }]}>
            {props.title} · {props.version ? `Version ${props.version}` : "Latest version"} · signed, read-only when opened
          </Text>
        </View>
      </View>
      <Text style={[styles.small, { color: colors.text2 }]}>
        Send it any way you like: {Platform.OS === "ios" ? "AirDrop, email, chat" : "email, chat"}. Whoever receives it can open it in
        Cadenza, and can pass it on like any file.
      </Text>
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Save file" kind="primary" busy={busy} onPress={() => void save()} testID="export-save" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  att: { flexDirection: "row", alignItems: "center", gap: 12, borderWidth: 1, borderRadius: 12, padding: 12 },
  xt: { fontFamily: MONO, fontSize: 10, fontWeight: "600", borderWidth: 1.5, borderRadius: 6, paddingHorizontal: 6, paddingVertical: 10 },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14.5, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
