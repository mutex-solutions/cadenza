import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { sourceHint } from "@cadenza/app-state";
import { uploadFiles } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { cadenzaFileName } from "./ExportSheet";

/**
 * ⋯ → Save a copy: a frozen copy you own, here or on another signed-in source. It goes through a .cadenza file, as on
 * the web, so it won't follow changes to the original.
 */
export function SaveCopySheet(props: { from: { source: string; id: string; title: string } | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { sources, nav, toast } = useShell();
  const targets = (sources.list ?? []).filter((s) => sources.conns[s.id]?.signedIn);
  const [to, setTo] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setTo(props.from?.source);
    setError("");
  }, [props.from]);

  async function save() {
    const f = props.from;
    const src = f ? sources.conns[f.source]?.client : undefined;
    const dest = to ? sources.conns[to]?.client : undefined;
    if (!f || !src || !dest || !to) return;
    setBusy(true);
    setError("");
    try {
      const out = await src.call("artifact-export", { params: { id: f.id }, body: {} });
      const res = await fetch(out.url);
      if (!res.ok) throw new Error("The copy couldn't be downloaded. Try again.");
      const data = await res.blob();
      const [ref] = await uploadFiles(dest, [{ data, name: cadenzaFileName(f.title), type: "application/octet-stream" }]);
      if (!ref) throw new Error("The copy couldn't be uploaded. Try again.");
      const opened = await dest.call("artifact-file-open", { body: { file: ref, accept: true } });
      toast("Saved a copy you own");
      props.onClose();
      if (opened.artifact_id) nav({ type: "open", source: to, id: opened.artifact_id });
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet visible={props.from !== null} title="Save a copy" onClose={props.onClose} testID="save-copy-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>A frozen copy you own. It won&apos;t follow changes to the original.</Text>
      {targets.length > 1 ? (
        <>
          <SectionLabel inSheet>To</SectionLabel>
          <CellGroup>
            {targets.map((s) => (
              <SheetItem
                key={s.id}
                kind="radio"
                label={s.name}
                hint={sourceHint(targets, s)}
                checked={to === s.id}
                onPress={() => setTo(s.id)}
              />
            ))}
          </CellGroup>
        </>
      ) : null}
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Save" kind="primary" busy={busy} disabled={!to} onPress={() => void save()} testID="save-copy" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
