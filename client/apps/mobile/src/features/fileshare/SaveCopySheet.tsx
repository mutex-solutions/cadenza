import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { sourceWords, cadenzaFileName, fileFrom, whileSignedIn } from "@cadenza/app-state";
import { downloadCopy, uploadFiles, PlainError } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { placesOf } from "../../lib/newPlace";
import { SourcePicker } from "../sources/SourcePicker";
import { useChosenSource } from "../sources/useChosenSource";

const notSaved = (name: string) => `You're no longer signed in to ${name}, so the copy wasn't saved.`;
/** The sign-in ended while the source was adding the copy: its answer is not known. */
const maybeSaved = (name: string) => `You're no longer signed in to ${name}. The copy may not have been saved.`;

/**
 * ⋯ → Save a copy: a frozen copy you own on another signed-in source. It goes through a .cadenza file, as on the web,
 * so it won't follow changes to the original.
 */
export function SaveCopySheet(props: { from: { source: string; id: string; title: string } | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { sources, nav, toast } = useShell();
  const targets = placesOf(sources).filter((s) => s.id !== props.from?.source);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // Each time it opens, not each time what is around it is drawn: the place somebody picked stays.
  const opening = props.from && `${props.from.source}/${props.from.id}`;
  const { to, asks, choose } = useChosenSource(targets, opening, targets[0]?.id);
  useEffect(() => setError(""), [opening]);

  async function save() {
    const f = props.from;
    const src = f ? sources.conns[f.source]?.client : undefined;
    const conn = to ? sources.conns[to] : undefined;
    if (!f || !src || !conn || !to) return;
    const target = targets.find((s) => s.id === to);
    const name = target ? sourceWords(sources.list, target) : "the source";
    // Asked before each request: the source may be signed out or removed while the copy is on its way.
    const still = () => sources.isSignedIn(to);
    const goOn = () => {
      if (!still()) throw new PlainError(notSaved(name));
    };
    const dest = whileSignedIn(conn.client, still);
    let adding = false;
    setBusy(true);
    setError("");
    try {
      goOn();
      const out = await src.call("artifact-export", { params: { id: f.id }, body: {} });
      const data = await downloadCopy(
        out.url,
        async (at) => !!(await fileFrom(src, at, { from: sources.conns[f.source]?.source.url, own: conn.source?.url })),
      );
      goOn();
      const [ref] = await uploadFiles(dest, [{ data, name: cadenzaFileName(f.title), type: "application/octet-stream" }], {
        before: goOn,
      });
      goOn();
      if (!ref) throw new PlainError("The copy couldn't be uploaded. Try again.");
      adding = true;
      const opened = await dest.call("artifact-file-open", {
        body: { file: ref, accept: true, source: sources.conns[f.source]?.source.url },
      });
      toast("Saved a copy you own");
      props.onClose();
      if (!opened.artifact_id || !still()) return;
      sources.library.returned(to, opened.artifact_id);
      nav({ type: "open", source: to, id: opened.artifact_id });
    } catch (e) {
      setError(still() ? errorText(e) : adding ? maybeSaved(name) : notSaved(name));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet visible={props.from !== null} title="Save a copy" onClose={props.onClose} testID="save-copy-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>
        A frozen copy you own{targets.length === 1 && targets[0] && to ? ` on ${sourceWords(sources.list, targets[0])}` : ""}. It won&apos;t
        follow changes to the original.
      </Text>
      <SourcePicker label="To" sources={targets} value={to} onChange={choose} evenOne={asks} />
      {to ? null : <Note>{targets.length ? "Choose a server." : "Sign in to a source first."}</Note>}
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Save" kind="primary" busy={busy} disabled={!to} onPress={() => void save()} testID="save-copy" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
