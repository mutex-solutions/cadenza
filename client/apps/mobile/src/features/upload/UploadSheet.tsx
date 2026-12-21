import { useEffect, useMemo, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { sourceHint, uploadProblem } from "@cadenza/app-state";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import type { FileRef, Machine } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { readFiles } from "../../native/files";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { Icon } from "../../ui/Icon";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
import {
  fileLine,
  publishUpload,
  uploadAudienceApplied,
  uploadRetryId,
  uploadTitle,
  type PendingFile,
  type UploadAudience,
} from "./uploads";

/** Files to upload: picked, shared into Cadenza, or photos already converted. */
export interface PendingUpload {
  files: PendingFile[];
  photos?: UploadItem[];
  /** The title to use instead of the first file's name (a camera upload's "Photo, 20 Dec 14:05"). */
  title?: string;
}

/** One row of the sheet: a file, why it can't go (if so), and how far it got. */
interface Row {
  file: PendingFile;
  photo?: UploadItem;
  problem: string | null;
  state: "waiting" | "uploading" | "done";
}

function rowsOf(p: PendingUpload | null): Row[] {
  if (!p) return [];
  const files: Row[] = p.files.map((f) => ({
    file: f,
    // An unknown size (some shares) is left to the server to check; a photo is checked after it shrinks to WebP.
    problem: uploadProblem({ name: f.name, type: f.type, size: f.photo ? 1 : (f.size ?? 1) }),
    state: "waiting",
  }));
  const photos: Row[] = (p.photos ?? []).map((x) => ({
    file: { uri: "", name: x.name, type: x.type, size: x.data.size },
    photo: x,
    problem: uploadProblem({ name: x.name, type: x.type, size: x.data.size }),
    state: "waiting",
  }));
  return [...files, ...photos];
}

/** The mark in a file's tile, e.g. PDF. */
const extOf = (name: string) => (/\.([A-Za-z0-9]{1,8})$/.exec(name)?.[1] ?? "FILE").toUpperCase().slice(0, 4);

type Choice = "owner" | "machine" | "agents";

/**
 * The upload sheet: the files, a name, where they go and who can read them. Nothing leaves the phone until Done:
 * then the files go to the chosen source only, become one artifact and open.
 */
export function UploadSheet(props: { pending: PendingUpload | null; onClose: () => void; onDone: (source: string, id: string) => void }) {
  const { colors } = useTheme();
  const { sources, toast } = useShell();
  const targets = (sources.list ?? []).filter((s) => sources.conns[s.id]?.signedIn);
  const [to, setTo] = useState<string | undefined>(targets[0]?.id);
  // Sources can sign in after the sheet is set up (a file shared into a cold app): pick one once there is one.
  const targetIds = targets.map((s) => s.id).join("\n");
  useEffect(() => {
    if (!to || !targetIds.split("\n").includes(to)) setTo(targetIds ? targetIds.split("\n")[0] : undefined);
  }, [to, targetIds]);
  const [rows, setRows] = useState<Row[]>(() => rowsOf(props.pending));
  // Refs of files already sent, per source: a Done that failed after the files went up does not send them again.
  const sent = useRef(new Map<string, FileRef[]>());
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [title, setTitle] = useState("");
  const [choice, setChoice] = useState<Choice>("owner");
  const [machine, setMachine] = useState<Machine | null>(null);
  const retryId = useRef(uploadRetryId());
  const conn = to ? sources.conns[to] : undefined;
  const client = conn?.client;

  const ok = useMemo(() => rows.filter((r) => !r.problem), [rows]);
  useEffect(() => {
    const r = rowsOf(props.pending);
    setRows(r);
    setTitle(props.pending?.title ?? uploadTitle(r.filter((x) => !x.problem).map((x) => x.file)));
    setChoice("owner");
    setError("");
    sent.current = new Map();
    retryId.current = uploadRetryId();
  }, [props.pending]);

  // "Agents on <machine>": the first machine paired with the source.
  useEffect(() => {
    let live = true;
    setMachine(null);
    client?.call("machines").then(
      (m) => live && setMachine(m?.machines?.[0] ?? null),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);

  // The files leave the phone only here, after Done, and only to the source chosen in To.
  async function send(c: NonNullable<typeof client>, id: string): Promise<FileRef[]> {
    const have = sent.current.get(id);
    if (have) return have;
    const mark = (i: number, state: Row["state"]) => setRows((rs) => rs.map((x, j) => (j === i ? { ...x, state } : x)));
    setRows((rs) => rs.map((x) => ({ ...x, state: "waiting" })));
    const out: FileRef[] = [];
    for (const [i, r] of rows.entries()) {
      if (r.problem) continue;
      mark(i, "uploading");
      try {
        const items = r.photo ? [r.photo] : await readFiles([r.file]);
        out.push(...(await uploadFiles(c, items)));
      } catch (err) {
        mark(i, "waiting");
        throw err;
      }
      mark(i, "done");
    }
    sent.current.set(id, out);
    return out;
  }

  async function done() {
    if (!conn || !to) return;
    const audience: UploadAudience =
      choice === "machine" && machine
        ? { rule: "machine", machine_id: machine.id, hidden: false }
        : { rule: choice === "agents" ? "agents" : "owner", hidden: false };
    setBusy(true);
    setError("");
    try {
      const refs = await send(conn.client, to);
      const fallback = props.pending?.title ?? uploadTitle(ok.map((r) => r.file));
      const out = await publishUpload(conn.client, refs, ok.length > 1 ? title.trim() || fallback : fallback, audience, retryId.current);
      if (!uploadAudienceApplied(out, audience)) {
        // An older server ignored the audience in the upload call: apply it now.
        try {
          await conn.client.call("artifact-access-set", { params: { id: out.artifact_id }, body: audience });
        } catch {
          throw new Error("Uploaded, but who can read it was not applied. Try again.");
        }
      }
      toast(ok.length === 1 ? "File added" : `${ok.length} files added as one upload`);
      props.onDone(conn.source.id, out.artifact_id);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const n = rows.length;
  return (
    <Sheet
      visible={props.pending !== null}
      title={`${busy ? "Uploading" : "Upload"} ${n} ${n === 1 ? "file" : "files"}`}
      onClose={props.onClose}
      testID="upload-sheet"
    >
      <View style={styles.list}>
        {rows.map((r, i) => (
          <View key={`${r.file.name}-${i}`} style={[styles.up, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
            <View
              style={[
                styles.xt,
                r.problem
                  ? { backgroundColor: colors.dangerSoft, borderColor: colors.dangerSoft }
                  : { backgroundColor: colors.sheet, borderColor: colors.lineStrong },
              ]}
            >
              <Text style={[styles.xtText, { color: r.problem ? colors.danger : colors.text2 }]}>{extOf(r.file.name)}</Text>
            </View>
            <View style={styles.tx}>
              <Text numberOfLines={1} style={[styles.name, { color: colors.text }]}>
                {r.file.name}
              </Text>
              <Text style={[styles.small, { color: r.problem ? colors.danger : colors.muted }]}>{r.problem ?? fileLine(r.file)}</Text>
              {!r.problem && busy && r.state !== "done" ? (
                <View style={[styles.bar, { backgroundColor: colors.surface }]}>
                  <View
                    testID={r.state === "uploading" ? "upload-progress" : undefined}
                    style={[styles.barFill, { backgroundColor: colors.accent, width: r.state === "uploading" ? "50%" : "0%" }]}
                  />
                </View>
              ) : null}
            </View>
            {r.problem ? (
              <Icon name="x" size={18} color={colors.danger} />
            ) : r.state === "done" ? (
              <View accessibilityLabel={`${r.file.name} uploaded`} style={[styles.ok, { backgroundColor: colors.good }]}>
                <Icon name="check" size={14} color={colors.bg} strokeWidth={2.8} />
              </View>
            ) : null}
          </View>
        ))}
      </View>
      {ok.length > 1 ? (
        <>
          <Field label="Name" value={title} onChangeText={setTitle} testID="upload-title" />
          <Note>These files become one upload, so they stay together.</Note>
        </>
      ) : null}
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
      {ok.length ? (
        <>
          <SectionLabel inSheet>{`Who can read ${n > 1 ? "them" : "it"}`}</SectionLabel>
          <CellGroup>
            <SheetItem kind="radio" label="Only you, for now" checked={choice === "owner"} onPress={() => setChoice("owner")} />
            {machine ? (
              <SheetItem
                kind="radio"
                label={`Agents on ${machine.name}`}
                checked={choice === "machine"}
                onPress={() => setChoice("machine")}
              />
            ) : null}
            <SheetItem kind="radio" label="All my agents" checked={choice === "agents"} onPress={() => setChoice("agents")} />
          </CellGroup>
        </>
      ) : (
        <Note>Nothing here can be uploaded.</Note>
      )}
      {error ? (
        <Note tone="error" testID="upload-error">
          {error}
        </Note>
      ) : null}
      {!to ? <Note tone="error">Sign in to a source first (⋯ → Sources).</Note> : null}
      {ok.length ? (
        <Button testID="upload-done" title="Done" kind="primary" busy={busy} disabled={!to} onPress={() => void done()} />
      ) : (
        <Button testID="upload-done" title="Close" kind="primary" onPress={props.onClose} />
      )}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  list: { gap: 8 },
  up: { flexDirection: "row", alignItems: "center", gap: 12, paddingVertical: 10, paddingHorizontal: 12, borderRadius: 12, borderWidth: 1 },
  xt: { width: 38, height: 44, borderRadius: 6, borderWidth: 1.5, alignItems: "center", justifyContent: "flex-end", paddingBottom: 6 },
  xtText: { fontFamily: MONO, fontSize: 10, fontWeight: "600" },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14.5, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5 },
  bar: { height: 3, borderRadius: 2, overflow: "hidden", marginTop: 4 },
  barFill: { height: "100%" },
  ok: { width: 24, height: 24, borderRadius: 12, alignItems: "center", justifyContent: "center" },
});
