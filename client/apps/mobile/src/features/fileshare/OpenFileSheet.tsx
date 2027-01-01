import { useEffect, useState, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { sourceWords, cadenzaFile, haveLine, sharpChoice, uploadTo } from "@cadenza/app-state";
import { clipTitle, type Client } from "@cadenza/app-transport";
import type { FileRef, OpenFileOutput } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { placesOf } from "../../lib/newPlace";
import { SourcePicker } from "../sources/SourcePicker";
import { useChosenSource } from "../sources/useChosenSource";
import { LiveText } from "../../ui/spoken";
import { useVeryLargeText } from "../../ui/useLargeText";

/** The source a file goes to. */
interface Place {
  id: string;
  client: Client;
}

/** The title a file brings, on one line and without marks that turn text around: older sources pass it on as it is. */
const titleLine = (title: string) => clipTitle(title, 400).replace(/[\s\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]+/g, " ");

/**
 * Add → Open a .cadenza file, read-only, in the source it starts with or another one picked here. From someone new it first
 * says who sent what, and it says when you already have it.
 */
export function OpenFileSheet(props: { visible: boolean; from: string | undefined; onClose: () => void }) {
  const { colors } = useTheme();
  const { nav, sources } = useShell();
  const places = placesOf(sources);
  const { to, asks, choose } = useChosenSource(places, props.visible, props.from);
  const [file, setFile] = useState<FileRef | null>(null);
  const [preview, setPreview] = useState<OpenFileOutput | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A file is on the source it was sent to: for another one it is chosen again.
  useEffect(() => {
    if (!props.visible) return;
    setFile(null);
    setPreview(null);
    setError("");
  }, [props.visible, to]);

  function show(at: string, id: string) {
    props.onClose();
    nav({ type: "open", source: at, id });
  }

  async function open(at: Place, ref: FileRef, accept: boolean, check: boolean) {
    const out = await at.client.call("artifact-file-open", { body: { file: ref, accept, check } });
    if (out.status === "opened" && out.artifact_id) {
      sources.library.returned(at.id, out.artifact_id);
      return show(at.id, out.artifact_id);
    }
    setFile(ref);
    setPreview(out);
  }

  /** Does it on the source chosen now, whatever is chosen by the time it ends. */
  async function run(f: (at: Place) => Promise<void>) {
    const client = to && sources.conns[to]?.client;
    if (!client) return;
    setBusy(true);
    setError("");
    try {
      await f({ id: to, client });
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  async function pick(at: Place) {
    const first = cadenzaFile(await pickFiles());
    // Android's Back in the phone's file screen leads to the library, not to a sheet that asks again.
    if (!first) return props.onClose();
    const [ref] = await uploadTo(at.client, await readFiles([first], sharpChoice(at.client)));
    if (ref) await open(at, ref, false, true);
  }

  const have = preview?.have;
  const place = places.find((p) => p.id === to);
  const name = place && sourceWords(sources.list, place);
  return (
    <Sheet visible={props.visible} title="Open a .cadenza file" onClose={props.onClose} step={preview?.status} testID="open-file-sheet">
      {to && have && file ? (
        <>
          <LiveText style={[styles.hint, { color: colors.text }]}>{haveLine(have, preview.version)}</LiveText>
          <Two>
            <Half>
              <Button title="Add anyway" busy={busy} onPress={() => void run((at) => open(at, file, true, false))} testID="open-file-add" />
            </Half>
            <Half>
              <Button title="Open" kind="primary" onPress={() => show(to, have.artifact_id)} testID="open-file-have" />
            </Half>
          </Two>
        </>
      ) : to && preview && file ? (
        <>
          <Text style={[styles.hint, { color: colors.text }]}>
            <Text style={{ fontWeight: "700" }}>{preview.sender.name}</Text> ({preview.sender.fingerprint}) is new to you. They sent “
            {titleLine(preview.title)}” (v
            {preview.version}, {preview.files} {preview.files === 1 ? "file" : "files"}).
          </Text>
          <Two>
            <Half>
              <Button title="Don't open" onPress={props.onClose} />
            </Half>
            <Half>
              <Button
                title="Open it"
                kind="primary"
                busy={busy}
                onPress={() => void run((at) => open(at, file, true, true))}
                testID="open-file-accept"
              />
            </Half>
          </Two>
        </>
      ) : (
        <>
          <Text style={[styles.hint, { color: colors.text2 }]}>
            An artifact someone exported for you. It opens read-only{name ? ` in ${name}` : ""}.
          </Text>
          {/* Not while a file is on its way to the source shown. */}
          {busy ? null : <SourcePicker label="To" sources={places} value={to} onChange={choose} evenOne={asks} />}
          {to ? null : <Note>{places.length ? "Choose a server." : "Sign in to a source first."}</Note>}
          <Button title="Choose a file" icon="upload" busy={busy} disabled={!to} onPress={() => void run(pick)} testID="open-file-choose" />
        </>
      )}
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}

/** Two buttons beside each other. With very large text they are under each other: half the width has no room for a word. */
const Two = (props: { children: ReactNode }) => <View style={[styles.two, useVeryLargeText() && styles.under]}>{props.children}</View>;
const Half = (props: { children: ReactNode }) => <View style={useVeryLargeText() ? undefined : styles.fill}>{props.children}</View>;

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  two: { flexDirection: "row", gap: 10 },
  under: { flexDirection: "column" },
  fill: { flex: 1 },
});
