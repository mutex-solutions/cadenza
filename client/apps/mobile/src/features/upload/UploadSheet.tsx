import { useEffect, useMemo, useRef, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { fileKind, retryDelay, sharpChoice, uploadProblem, uploadTitle } from "@cadenza/app-state";
import { ApiError, uploadFiles, type UploadItem, PlainError } from "@cadenza/app-transport";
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
import { placesOf, startPlace } from "../../lib/newPlace";
import { notePrefs } from "../../native/notePrefs";
import { placeAnswered, useSavedPlace } from "../../native/newPlace";
import { PlaceChoice } from "../place/PlaceChoice";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { fileLine, publishUpload, uploadAudienceApplied, uploadRetryId, type PendingFile, type UploadAudience } from "./uploads";

/** Files to upload: picked, shared into Cadenza, or photos already converted. */
export interface PendingUpload {
  files: PendingFile[];
  photos?: UploadItem[];
  /** The title to use instead of the first file's name (a camera upload's "Photo, 20 Dec 14:05"). */
  title?: string;
}

/** One row of the sheet: a file, why it can't go (if so), and how far it got. */
interface Row {
  key: number;
  file: PendingFile;
  photo?: UploadItem;
  problem: string | null;
  /** The source that refused it, when the problem is that source's answer: another source may take the file. */
  refusedBy?: string;
  state: "waiting" | "uploading" | "done";
  /** Where the file went and what the source stored it as: a second Done does not send it again. */
  sent?: { to: string; refs: FileRef[] };
}

function rowsOf(p: PendingUpload | null): Row[] {
  if (!p) return [];
  const files: Omit<Row, "key">[] = p.files.map((f) => ({
    file: f,
    // An unknown size (some shares) is left to the server to check; a photo is checked after it shrinks to WebP.
    problem: f.problem ?? uploadProblem({ name: f.name, type: f.type, size: f.photo ? 1 : (f.size ?? 1) }),
    state: "waiting",
  }));
  const photos: Omit<Row, "key">[] = (p.photos ?? []).map((x) => ({
    file: { uri: "", name: x.name, type: x.type, size: x.data.size },
    photo: x,
    problem: uploadProblem({ name: x.name, type: x.type, size: x.data.size }),
    state: "waiting",
  }));
  return [...files, ...photos].map((r, key) => ({ ...r, key }));
}

/** The toast after Done: what was added, and any file the source refused. */
function addedText(added: number, refused: string[]): string {
  const base = added === 1 ? "File added" : `${added} files added as one upload`;
  return refused.length ? `${base}. Not uploaded: ${refused.join(", ")}` : base;
}

/** The mark in a file's tile, e.g. PDF: the word its line says, cut to fit. */
const markOf = (file: PendingFile) => fileKind(file).toUpperCase().slice(0, 4);

/** Who reads the upload: only you, all your agents, or the agents on one CLI (its id). */
type Choice = "owner" | "agents" | { machine: string };

/**
 * The upload sheet: the files, a name, where they go and who can read them. Nothing leaves the phone until Done:
 * then the files go to the chosen source only, become one artifact and open. A file that can't go says why on its
 * row and can be taken off the list; the others still go.
 */
export function UploadSheet(props: { pending: PendingUpload | null; onClose: () => void; onDone: (source: string, id: string) => void }) {
  const { colors } = useTheme();
  const { sources, toast } = useShell();
  const targets = placesOf(sources);
  const saved = useSavedPlace(props.pending);
  /** Where it goes without asking; none until the choice is read. */
  const start = saved === undefined ? undefined : startPlace(sources, saved);
  /** Picked for these files; when that source signs out, the sheet asks again rather than taking another. */
  const [picked, setPicked] = useState<string>();
  const [keep, setKeep] = useState(false);
  const to = picked === undefined ? start : targets.find((s) => s.id === picked)?.id;
  const asks = saved !== undefined && start === undefined;
  const [rows, setRows] = useState<Row[]>(() => rowsOf(props.pending));
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // The name the owner typed; null while it still follows the files.
  const [typed, setTyped] = useState<string | null>(null);
  const [choice, setChoice] = useState<Choice>("owner");
  const [machines, setMachines] = useState<Machine[]>([]);
  const [noMachines, setNoMachines] = useState(false);
  // A CLI is paired with one source: when the files go to another, they are for you only until you pick again.
  const who = typeof choice === "string" || machines.some((m) => m.id === choice.machine) ? choice : "owner";
  const retryId = useRef(uploadRetryId());
  const conn = to ? sources.conns[to] : undefined;
  const client = conn?.client;

  const ok = useMemo(() => rows.filter((r) => !r.problem), [rows]);
  const nameOf = (list: Row[]) => props.pending?.title ?? uploadTitle(list.map((r) => r.file.name));
  const title = typed ?? nameOf(ok);
  useEffect(() => {
    setRows(rowsOf(props.pending));
    setTyped(null);
    setChoice("owner");
    setPicked(undefined);
    setKeep(false);
    setError("");
    retryId.current = uploadRetryId();
  }, [props.pending]);

  // What one source refused is tried again when the files are to go to another.
  useEffect(() => {
    const elsewhere = (r: Row) => r.refusedBy !== undefined && r.refusedBy !== to;
    setRows((all) => (all.some(elsewhere) ? all.map((r) => (elsewhere(r) ? { ...r, problem: null, refusedBy: undefined } : r)) : all));
  }, [to]);

  function remove(key: number) {
    const left = rows.filter((r) => r.key !== key);
    if (!left.length) return props.onClose();
    setRows(left);
    // Other files now: not a second try of the same upload.
    retryId.current = uploadRetryId();
  }

  // "Agents on <CLI>": every CLI paired with the source, asked for each time the sheet opens and again until it answers.
  const open = props.pending !== null;
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    setMachines([]);
    setNoMachines(false);
    const load = (attempt: number) =>
      client?.call("machines").then(
        (m) => {
          if (!live) return;
          setMachines(m?.machines ?? []);
          setNoMachines(false);
        },
        () => {
          if (!live) return;
          setNoMachines(true);
          timer = setTimeout(() => void load(attempt + 1), retryDelay(attempt));
        },
      );
    if (open) void load(0);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, open]);

  // The files leave the phone only here, after Done, and only to the source chosen in To.
  async function send(c: NonNullable<typeof client>, id: string): Promise<Row[]> {
    let next = rows.map((r): Row => (r.sent?.to === id ? r : { ...r, state: "waiting", sent: undefined }));
    const put = (key: number, change: Partial<Row>) => {
      next = next.map((x) => (x.key === key ? { ...x, ...change } : x));
      setRows(next);
    };
    setRows(next);
    const sharp = sharpChoice(c);
    for (const r of next) {
      if (r.problem || r.sent) continue;
      put(r.key, { state: "uploading" });
      try {
        const items = r.photo ? [r.photo] : await readFiles([r.file], sharp);
        put(r.key, { state: "done", sent: { to: id, refs: await uploadFiles(c, items) } });
      } catch (err) {
        // The source refused this file itself (its name, type or size): say so on its row and go on with the rest.
        const refused = err instanceof ApiError && err.kind === "invalid";
        put(r.key, refused ? { state: "waiting", problem: `${err.message}. Not uploaded.`, refusedBy: id } : { state: "waiting" });
        if (!refused) throw err;
      }
    }
    return next;
  }

  async function done() {
    if (!conn || !to) return;
    setBusy(true);
    setError("");
    // "Only you" is just that, unless new things may show agents their title.
    const hidden = who === "owner" && (await notePrefs.start()) === "owner";
    const audience: UploadAudience = typeof who === "string" ? { rule: who, hidden } : { rule: "machine", machine_id: who.machine, hidden };
    try {
      const after = await send(conn.client, to);
      const went = after.filter((r) => r.sent);
      if (!went.length) return;
      const tried = new Set(ok.map((r) => r.key));
      const refused = after.filter((r) => r.problem && tried.has(r.key));
      const out = await publishUpload(
        conn.client,
        went.flatMap((r) => r.sent?.refs ?? []),
        typed?.trim() || nameOf(went),
        audience,
        retryId.current,
      );
      if (!uploadAudienceApplied(out, audience)) {
        // An older server ignored the audience in the upload call: apply it now.
        try {
          await conn.client.call("artifact-access-set", { params: { id: out.artifact_id }, body: audience });
        } catch {
          throw new PlainError("Uploaded, but who can read it was not applied. Try again.");
        }
      }
      if (asks) void placeAnswered(to, keep);
      toast(
        addedText(
          went.length,
          refused.map((r) => r.file.name),
        ),
      );
      props.onDone(conn.source.id, out.artifact_id);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const n = ok.length || rows.length;
  return (
    <Sheet
      visible={props.pending !== null}
      title={`${busy ? "Uploading" : "Upload"} ${n} ${n === 1 ? "file" : "files"}`}
      onClose={props.onClose}
      step={rows.map((r) => r.key).join()}
      testID="upload-sheet"
    >
      <View style={styles.list}>
        {rows.map((r) => (
          <View key={r.key} style={[styles.up, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
            <View
              style={[
                styles.xt,
                r.problem
                  ? { backgroundColor: colors.dangerSoft, borderColor: colors.dangerSoft }
                  : { backgroundColor: colors.sheet, borderColor: colors.lineStrong },
              ]}
            >
              <Text style={[styles.xtText, { color: r.problem ? colors.danger : colors.text2 }]}>{markOf(r.file)}</Text>
            </View>
            <View style={styles.tx}>
              <Text style={[styles.name, { color: colors.text }]}>{r.file.name}</Text>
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
            {r.state === "done" && !r.problem ? (
              <View accessibilityLabel={`${r.file.name} uploaded`} style={[styles.ok, { backgroundColor: colors.good }]}>
                <Icon name="check" size={14} color={colors.bg} strokeWidth={2.8} />
              </View>
            ) : null}
            {!busy ? (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Remove ${r.file.name}`}
                onPress={() => remove(r.key)}
                style={styles.remove}
              >
                <Icon name="close" size={18} color={r.problem ? colors.danger : colors.muted} />
              </Pressable>
            ) : null}
          </View>
        ))}
      </View>
      {ok.length ? <Field label="Name" value={title} onChangeText={setTyped} testID="upload-title" /> : null}
      {ok.length > 1 ? <Note>These files become one upload, so they stay together.</Note> : null}
      {saved === undefined || !targets.length ? null : targets.length === 1 && to && !asks ? (
        <Note testID="upload-to">{`To ${targets[0]?.name}`}</Note>
      ) : (
        <PlaceChoice label="To" places={targets} value={to} onChange={setPicked} asks={asks} keep={keep} onKeep={setKeep} />
      )}
      {ok.length ? (
        <>
          <SectionLabel inSheet>{`Who can read ${n > 1 ? "them" : "it"}`}</SectionLabel>
          <CellGroup>
            <SheetItem kind="radio" label="Only you, for now" checked={who === "owner"} onPress={() => setChoice("owner")} />
            {machines.map((m) => (
              <SheetItem
                key={m.id}
                kind="radio"
                label={`Agents on ${m.name}`}
                checked={typeof who === "object" && who.machine === m.id}
                onPress={() => setChoice({ machine: m.id })}
              />
            ))}
            <SheetItem kind="radio" label="All my agents" checked={who === "agents"} onPress={() => setChoice("agents")} />
          </CellGroup>
          <AlsoLinks about="artifact" client={client} />
          {noMachines ? <Note testID="upload-no-machines">Couldn&apos;t list your computers. Trying again…</Note> : null}
        </>
      ) : (
        <Note>Nothing here can be uploaded.</Note>
      )}
      {error ? (
        <Note tone="error" testID="upload-error">
          {error}
        </Note>
      ) : null}
      {targets.length && saved !== undefined && !to ? <Note testID="upload-choose">Choose where it goes first.</Note> : null}
      {!targets.length ? <Note tone="error">Sign in to a source first (⋯ → Sources).</Note> : null}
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
  xt: {
    minWidth: 38,
    minHeight: 44,
    paddingHorizontal: 3,
    borderRadius: 6,
    borderWidth: 1.5,
    alignItems: "center",
    justifyContent: "flex-end",
    paddingBottom: 6,
  },
  xtText: { fontFamily: MONO, fontSize: 10, fontWeight: "600" },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14.5, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5 },
  bar: { height: 3, borderRadius: 2, overflow: "hidden", marginTop: 4 },
  barFill: { height: "100%" },
  ok: { width: 24, height: 24, borderRadius: 12, alignItems: "center", justifyContent: "center" },
  remove: { width: 44, height: 44, marginRight: -8, alignItems: "center", justifyContent: "center" },
});
