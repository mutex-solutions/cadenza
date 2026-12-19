import { useEffect, useState } from "react";
import { StyleSheet, Text } from "react-native";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { readFiles } from "../../native/files";
import { Sheet } from "../../ui/Sheet";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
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
      <CellGroup>
        {names.map((f, i) => (
          <Cell key={`${f.name}-${i}`} icon="clip" title={f.name} sub={fileLine(f)} />
        ))}
      </CellGroup>
      {targets.length > 1 ? (
        <CellGroup>
          {targets.map((s) => (
            <SheetItem key={s.id} kind="radio" label={`To: ${s.name}`} checked={to === s.id} onPress={() => setTo(s.id)} />
          ))}
        </CellGroup>
      ) : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        Who can read them: only you. Agents can&apos;t read what you add until you allow it.
      </Text>
      {progress ? <Text style={[styles.small, { color: colors.text2 }]}>{progress}</Text> : null}
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
      {!to ? <Text style={[styles.small, { color: colors.danger }]}>Sign in to a source first (⋯ → Sources).</Text> : null}
      <Button
        testID="upload-done"
        title="Upload"
        kind="primary"
        busy={progress !== null}
        disabled={!to || names.length === 0}
        onPress={() => void upload()}
      />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
