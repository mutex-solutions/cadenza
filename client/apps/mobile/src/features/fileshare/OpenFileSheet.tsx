import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { cadenzaFile, haveLine, sharpChoice } from "@cadenza/app-state";
import { uploadFiles } from "@cadenza/app-transport";
import type { FileRef, OpenFileOutput } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { placesOf } from "../../lib/newPlace";
import { SourcePicker } from "../sources/SourcePicker";
import { LiveText } from "../../ui/spoken";

/** The title a file brings, on one line and without marks that turn text around: older sources pass it on as it is. */
const titleLine = (title: string) => title.slice(0, 400).replace(/[\s\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]+/g, " ");

/**
 * Add → Open a .cadenza file, read-only, in the source around it or another one picked here. From someone new it first
 * says who sent what, and it says when you already have it.
 */
export function OpenFileSheet(props: { visible: boolean; onClose: () => void; onSource: (id: string) => void }) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { nav, sources } = useShell();
  const to = sources.conns[sourceId]?.source.name;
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

  function show(id: string) {
    props.onClose();
    nav({ type: "open", source: sourceId, id });
  }

  async function open(ref: FileRef, accept: boolean, check: boolean) {
    const out = await client.call("artifact-file-open", { body: { file: ref, accept, check } });
    if (out.status === "opened" && out.artifact_id) {
      sources.library.returned(sourceId, out.artifact_id);
      return show(out.artifact_id);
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
    const first = cadenzaFile(await pickFiles());
    if (!first) return;
    const [ref] = await uploadFiles(client, await readFiles([first], sharpChoice(client)));
    if (ref) await open(ref, false, true);
  }

  const have = preview?.have;
  return (
    <Sheet visible={props.visible} title="Open a .cadenza file" onClose={props.onClose} step={preview?.status} testID="open-file-sheet">
      {have && file ? (
        <>
          <LiveText style={[styles.hint, { color: colors.text }]}>{haveLine(have, preview.version)}</LiveText>
          <View style={styles.two}>
            <View style={styles.fill}>
              <Button title="Add anyway" busy={busy} onPress={() => void run(() => open(file, true, false))} testID="open-file-add" />
            </View>
            <View style={styles.fill}>
              <Button title="Open" kind="primary" onPress={() => show(have.artifact_id)} testID="open-file-have" />
            </View>
          </View>
        </>
      ) : preview && file ? (
        <>
          <Text style={[styles.hint, { color: colors.text }]}>
            <Text style={{ fontWeight: "700" }}>{preview.sender.name}</Text> ({preview.sender.fingerprint}) is new to you. They sent “
            {titleLine(preview.title)}” (v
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
                onPress={() => void run(() => open(file, true, true))}
                testID="open-file-accept"
              />
            </View>
          </View>
        </>
      ) : (
        <>
          <Text style={[styles.hint, { color: colors.text2 }]}>
            An artifact someone exported for you. It opens read-only{to ? ` in ${to}` : ""}.
          </Text>
          {/* Not while a file is on its way to the source shown. */}
          {busy ? null : <SourcePicker label="To" sources={placesOf(sources)} value={sourceId} onChange={props.onSource} />}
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
