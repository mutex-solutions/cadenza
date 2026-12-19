import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { uploadFiles } from "@cadenza/app-transport";
import type { FileRef, OpenFileOutput } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/**
 * Add → Open a .cadenza file (ADR-0021, the mock's `openFileSheet`): it
 * opens read-only. From someone new it first says who sent what, and opens
 * only if you say so.
 */
export function OpenFileSheet(props: { visible: boolean; onClose: () => void }) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { nav } = useShell();
  const [file, setFile] = useState<FileRef | null>(null);
  const [preview, setPreview] = useState<OpenFileOutput | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!props.visible) return;
    setFile(null);
    setPreview(null);
    setError("");
  }, [props.visible]);

  async function open(ref: FileRef, accept: boolean) {
    const out = await client.call("artifact-file-open", { body: { file: ref, accept } });
    if (out.status === "opened" && out.artifact_id) {
      props.onClose();
      nav({ type: "open", source: sourceId, id: out.artifact_id });
      return;
    }
    setFile(ref);
    setPreview(out);
  }

  async function run(f: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await f();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  async function choose() {
    const picked = (await pickFiles()).filter((f) => /\.cadenza$/i.test(f.name));
    const first = picked[0];
    if (!first) return;
    const [ref] = await uploadFiles(client, await readFiles([first]));
    if (ref) await open(ref, false);
  }

  return (
    <Sheet visible={props.visible} title="Open a .cadenza file" onClose={props.onClose} testID="open-file-sheet">
      {preview && file ? (
        <>
          <Text style={[styles.hint, { color: colors.text }]}>
            <Text style={{ fontWeight: "700" }}>{preview.sender.name}</Text> ({preview.sender.fingerprint}) is new to you. They sent “
            {preview.title}” (v
            {preview.version}, {preview.files} {preview.files === 1 ? "file" : "files"}).
          </Text>
          <View style={styles.two}>
            <View style={styles.fill}>
              <Button title="Don't open" onPress={props.onClose} />
            </View>
            <View style={styles.fill}>
              <Button
                title="Open it"
                kind="primary"
                busy={busy}
                onPress={() => void run(() => open(file, true))}
                testID="open-file-accept"
              />
            </View>
          </View>
        </>
      ) : (
        <>
          <Text style={[styles.hint, { color: colors.text2 }]}>An artifact someone exported for you. It opens read-only.</Text>
          <Button title="Choose a file" icon="upload" busy={busy} onPress={() => void run(choose)} testID="open-file-choose" />
        </>
      )}
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  two: { flexDirection: "row", gap: 10 },
  fill: { flex: 1 },
});
