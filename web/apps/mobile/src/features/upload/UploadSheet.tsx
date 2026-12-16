import { useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { readFiles } from "../../native/files";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
import { CardButton } from "../artifact/CardButton";
import { fileLine, publishUpload, uploadIsOwnerOnly, uploadRetryId, uploadTitle, type PendingFile } from "./uploads";

/** Files to upload: picked, shared into Cadenza, or a photo already converted. */
export interface PendingUpload {
  files: PendingFile[];
  photos?: UploadItem[];
}

/**
 * The upload sheet (plan §5.7): the files with progress, where they go when
 * there are several sources, and who can read them (only you until you
 * allow an agent), then Done opens the new artifact.
 */
export function UploadSheet(props: { pending: PendingUpload | null; onClose: () => void; onDone: (source: string, id: string) => void }) {
  const { colors } = useTheme();
  const { sources, toast } = useShell();
  const targets = (sources.list ?? []).filter((s) => sources.conns[s.id]?.signedIn);
  const [to, setTo] = useState<string | undefined>(targets[0]?.id);
  const [progress, setProgress] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [retryId, setRetryId] = useState(() => uploadRetryId());
  useEffect(() => {
    setProgress(null);
    setError("");
    setRetryId(uploadRetryId());
  }, [props.pending]);

  const p = props.pending;
  const names: PendingFile[] = p
    ? [...p.files, ...(p.photos ?? []).map((x) => ({ uri: "", name: x.name, type: x.type, size: x.data.size }))]
    : [];
  async function upload() {
    const conn = to ? sources.conns[to] : undefined;
    if (!p || !conn) return;
    setError("");
    try {
      setProgress("Preparing…");
      const items = [...(await readFiles(p.files)), ...(p.photos ?? [])];
      const refs = await uploadFiles(conn.client, items, { onProgress: (done, total) => setProgress(`Uploading ${done} of ${total}`) });
      const out = await publishUpload(conn.client, refs, uploadTitle(names), { rule: "owner", hidden: false }, retryId);
      if (uploadIsOwnerOnly(out)) {
        toast("Uploaded");
      } else {
        // An older server ignored the audience in the upload call: apply it
        // now and tell the person it took a second step.
        try {
          await conn.client.call("artifact-access-set", {
            params: { id: out.artifact_id },
            body: { rule: "owner", hidden: false },
          });
        } catch {
          throw new Error("Uploaded, but Only you was not applied. Try again.");
        }
        toast("Uploaded. This server is older: Only you was applied separately.");
      }
      props.onDone(conn.source.id, out.artifact_id);
    } catch (err) {
      setError(errorText(err));
      setProgress(null);
    }
  }

  return (
    <Sheet visible={p !== null} title="Upload" onClose={props.onClose} testID="upload-sheet">
      {names.map((f, i) => (
        <View key={`${f.name}-${i}`} style={styles.file}>
          <Text style={[styles.name, { color: colors.text }]}>{f.name}</Text>
          <Text style={[styles.small, { color: colors.muted }]}>{fileLine(f)}</Text>
        </View>
      ))}
      {targets.length > 1
        ? targets.map((s) => (
            <SheetItem key={s.id} kind="radio" label={`To: ${s.name}`} checked={to === s.id} onPress={() => setTo(s.id)} />
          ))
        : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        Who can read them: only you. Agents can&apos;t read what you add until you allow it.
      </Text>
      {progress ? <Text style={[styles.small, { color: colors.text2 }]}>{progress}</Text> : null}
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
      {!to ? <Text style={[styles.small, { color: colors.danger }]}>Sign in to a source first (⋯ → Sources).</Text> : null}
      <View style={styles.actions}>
        <CardButton
          testID="upload-done"
          label="Upload"
          primary
          busy={progress !== null}
          disabled={!to || names.length === 0}
          onPress={() => void upload()}
        />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  file: { paddingHorizontal: 8, paddingVertical: 6 },
  name: { fontFamily: MONO, fontSize: 15, fontWeight: "700" },
  small: { fontFamily: MONO, fontSize: 12, paddingHorizontal: 8, paddingVertical: 4 },
  actions: { flexDirection: "row", justifyContent: "flex-end", padding: 8 },
});
