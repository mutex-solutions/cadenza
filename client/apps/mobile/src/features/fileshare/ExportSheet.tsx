import { useEffect, useState } from "react";
import { Platform, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { cadenzaFileName, fileFrom } from "@cadenza/app-state";
import { FILE_LIMIT_MS, fileAddress, PlainError, type Client } from "@cadenza/app-transport";
import type { ExportFileOutput } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { smallFile } from "../../lib/smallFile";
import { downloadToShare, shareFile, writeToShare } from "../../native/shareFile";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SheetField } from "../../ui/SheetField";

const NO_FILE = "Couldn't download the file. Try again.";
/** A bigger file than this doesn't fit in the app's memory beside the rest: the phone's own download puts it on the disk. */
const READ_MOST = 16 * 1024 * 1024;

/** Fetches the exported file, only from the source's own places; returns where it is on the phone. */
async function fetchExport(client: Client, made: ExportFileOutput, name: string): Promise<string> {
  const own = async (url: string) => !!(await fileFrom(client, url));
  if (made.file.size <= READ_MOST) {
    const data = await smallFile(made.url, own, READ_MOST, FILE_LIMIT_MS).catch((cause: unknown) => {
      throw new PlainError(NO_FILE, { cause });
    });
    if (data) return writeToShare(data, name);
    // Bigger than the source said.
  }
  const at = await fileAddress(made.url, own);
  if (!at) throw new PlainError(NO_FILE);
  return downloadToShare(at, name);
}

/** ⋯ → Export as a file: one signed, read-only .cadenza file of the version shown (the latest when none is given), through the share sheet. */
export function ExportSheet(props: { id: string | null; title: string; version?: number; onClose: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const [from, setFrom] = useState("");
  const [out, setOut] = useState<ExportFileOutput | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setFrom("");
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
      const sender = from.trim().normalize();
      const body = { ...(sender && { sender_name: sender }), ...(props.version && { version: props.version }) };
      const made = out ?? (await client.call("artifact-export", { params: { id: props.id }, body }));
      setOut(made);
      uri = await fetchExport(client, made, name);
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
          <Text style={[styles.name, { color: colors.text }]}>{cadenzaFileName(props.title)}</Text>
          <Text style={[styles.small, { color: colors.muted }]}>
            {props.title} · {props.version ? `Version ${props.version}` : "Latest version"} · signed, read-only when opened
          </Text>
        </View>
      </View>
      <SheetField
        label="Your name (kept from last time if empty)"
        value={from}
        onChangeText={(name) => {
          setFrom(name);
          // The file made before has the name from before.
          setOut(null);
        }}
        editable={!busy}
        autoComplete="name"
        autoCapitalize="words"
        testID="export-name"
      />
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
