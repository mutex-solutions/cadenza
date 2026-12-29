import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { cadenzaFileName, fileFrom } from "@cadenza/app-state";
import { downloadCopy, uploadFiles, PlainError } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SourcePicker } from "../sources/SourcePicker";

/**
 * ⋯ → Save a copy: a frozen copy you own on another signed-in source. It goes through a .cadenza file, as on the web,
 * so it won't follow changes to the original.
 */
export function SaveCopySheet(props: { from: { source: string; id: string; title: string } | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { sources, nav, toast } = useShell();
  const targets = (sources.list ?? []).filter((s) => s.id !== props.from?.source && sources.conns[s.id]?.signedIn);
  const [to, setTo] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const first = targets[0]?.id;
  // Each time it opens, not each time what is around it is drawn: the place somebody picked stays.
  const opened = props.from !== null;
  useEffect(() => {
    setTo(first);
    setError("");
  }, [opened, props.from?.source, props.from?.id, first]);

  async function save() {
    const f = props.from;
    const src = f ? sources.conns[f.source]?.client : undefined;
    const dest = to ? sources.conns[to]?.client : undefined;
    if (!f || !src || !dest || !to) return;
    setBusy(true);
    setError("");
    try {
      const out = await src.call("artifact-export", { params: { id: f.id }, body: {} });
      const data = await downloadCopy(
        out.url,
        async (at) => !!(await fileFrom(src, at, { from: sources.conns[f.source]?.source.url, own: sources.conns[to]?.source?.url })),
      );
      const [ref] = await uploadFiles(dest, [{ data, name: cadenzaFileName(f.title), type: "application/octet-stream" }]);
      if (!ref) throw new PlainError("The copy couldn't be uploaded. Try again.");
      const opened = await dest.call("artifact-file-open", {
        body: { file: ref, accept: true, source: sources.conns[f.source]?.source.url },
      });
      toast("Saved a copy you own");
      props.onClose();
      if (!opened.artifact_id) return;
      sources.library.returned(to, opened.artifact_id);
      nav({ type: "open", source: to, id: opened.artifact_id });
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet visible={props.from !== null} title="Save a copy" onClose={props.onClose} testID="save-copy-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>
        A frozen copy you own{targets.length === 1 ? ` on ${targets[0]?.name}` : ""}. It won&apos;t follow changes to the original.
      </Text>
      <SourcePicker label="To" sources={targets} value={to} onChange={setTo} />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Save" kind="primary" busy={busy} disabled={!to} onPress={() => void save()} testID="save-copy" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
