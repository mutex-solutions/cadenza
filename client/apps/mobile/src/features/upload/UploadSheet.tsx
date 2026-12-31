import { useEffect, useMemo, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { sourceWords, onlyYouAudience, roomFor, sharpChoice, uploadProblem, uploadTitle, uploadTo } from "@cadenza/app-state";
import { ApiError, withStored, type UploadItem, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { readFiles } from "../../native/files";
import { sharedFiles } from "../../native/sharedFiles";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { placesOf, startPlace } from "../../lib/newPlace";
import { placeAnswered, useSavedPlace } from "../../native/newPlace";
import { PlaceChoice } from "../place/PlaceChoice";
import { useChosenSource } from "../sources/useChosenSource";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { UploadRow, type Row } from "./UploadRow";
import { publishUpload, uploadAudienceApplied, uploadRetryId, type PendingFile, type UploadAudience } from "./uploads";
import { useMachines } from "./useMachines";

/** Files to upload: picked, shared into Cadenza, or photos already converted. */
export interface PendingUpload {
  files: PendingFile[];
  photos?: UploadItem[];
  /** The title to use instead of the first file's name (a camera upload's "Photo, 20 Dec 14:05"). */
  title?: string;
}

function rowsOf(p: PendingUpload | null) {
  if (!p) return { fit: [], over: "" };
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
  const rows = [...files, ...photos].map((r, key) => ({ ...r, key, name: r.file.name }));
  return roomFor(0, rows, (row) => (row.problem ? 0 : 1));
}

/** The toast after Done: what was added, and any file the source refused. */
function addedText(added: number, refused: string[]): string {
  const base = added === 1 ? "File added" : `${added} files added as one upload`;
  return refused.length ? `${base}. Not uploaded: ${refused.join(", ")}` : base;
}

/** Who reads the upload: only you, all your agents, or the agents on one CLI (its id). */
type Choice = "owner" | "agents" | { machine: string };

/**
 * The upload sheet: the files, a name, where they go and who can read them. Nothing leaves the phone until Done:
 * then the files go to the chosen source only, become one artifact and open. A file that can't go says why on its
 * row and can be taken off the list; the others still go.
 */
export function UploadSheet(props: {
  pending: PendingUpload | null;
  onClose: () => void;
  /** An upload arrived. The one called is that of the render Done was pressed in: other files can be pending by then. */
  onDone: (source: string, id: string) => void;
}) {
  const { sources, toast } = useShell();
  const targets = placesOf(sources);
  const saved = useSavedPlace(props.pending);
  /** Where it goes without asking; none until the choice is read. */
  const start = saved === undefined ? undefined : startPlace(sources, saved);
  // Chosen for these files; when that source goes, the sheet asks again. Nothing is until the phone read where they start.
  const chosen = useChosenSource(saved === undefined ? [] : targets, props.pending, start);
  const [keep, setKeep] = useState(false);
  const { to } = chosen;
  const asks = saved !== undefined && start === undefined;
  const { fit, over } = useMemo(() => rowsOf(props.pending), [props.pending]);
  const [rows, setRows] = useState<Row[]>(fit);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // The name the owner typed; null while it still follows the files.
  const [typed, setTyped] = useState<string | null>(null);
  const [choice, setChoice] = useState<Choice>("owner");
  const conn = to ? sources.conns[to] : undefined;
  const client = conn?.client;
  const { machines, noMachines } = useMachines(client, props.pending !== null);
  // A CLI is paired with one source: when the files go to another, they are for you only until you pick again.
  const who = typeof choice === "string" || machines.some((m) => m.id === choice.machine) ? choice : "owner";
  const retryId = useRef(uploadRetryId());
  /** What the rows, the error and busy are about: an upload that still runs once others took its place leaves them alone. */
  const shown = useRef(props.pending);

  const ok = useMemo(() => rows.filter((r) => !r.problem), [rows]);
  const nameOf = (list: Row[]) => props.pending?.title ?? uploadTitle(list.map((r) => r.file.name));
  const title = typed ?? nameOf(ok);
  useEffect(() => {
    shown.current = props.pending;
    setBusy(false);
    setRows(fit);
    setTyped(null);
    setChoice("owner");
    setKeep(false);
    setError("");
    retryId.current = uploadRetryId();
  }, [props.pending, fit]);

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

  // The files leave the phone only here, after Done, and only to the source chosen in To.
  async function send(c: NonNullable<typeof client>, id: string, from: Row[], show: (rows: Row[]) => void): Promise<Row[]> {
    let next = from.map((r): Row => (r.sent?.to === id ? r : { ...r, state: "waiting", sent: undefined }));
    const put = (key: number, change: Partial<Row>) => {
      next = next.map((x) => (x.key === key ? { ...x, ...change } : x));
      show(next);
    };
    show(next);
    const sharp = sharpChoice(c);
    for (const r of next) {
      if (r.problem || r.sent) continue;
      put(r.key, { state: "uploading" });
      try {
        const items = r.photo ? [r.photo] : await readFiles([r.file], sharp);
        put(r.key, { state: "done", sent: { to: id, refs: await uploadTo(c, items) } });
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
    const upload = props.pending;
    if (!conn || !to || !upload) return;
    const still = () => shown.current === upload;
    // Read now: after a wait it is the id of the files that took their place.
    const retry = retryId.current;
    setBusy(true);
    setError("");
    // The upload goes on when the sheet is closed meanwhile, and still reads its files.
    const letGo = sharedFiles.hold(rows.map((r) => r.file));
    const audience: UploadAudience =
      who === "owner"
        ? onlyYouAudience
        : { ...(typeof who === "string" ? { rule: who } : { rule: "machine", machine_id: who.machine }), hidden: false };
    try {
      let after = rows;
      const show = (all: Row[]) => still() && setRows(all);
      const sent = () => after.filter((r) => r.sent);
      const bringUp = async () => {
        after = await send(conn.client, to, after, show);
        return sent().flatMap((r) => r.sent?.refs ?? []);
      };
      const lost = () => {
        after = after.map((r) => (r.sent ? { ...r, state: "waiting", sent: undefined } : r));
        show(after);
      };
      const publish = async (files: FileRef[]) =>
        sent().length ? publishUpload(conn.client, files, typed?.trim() || nameOf(sent()), audience, retry) : undefined;
      const out = await withStored(bringUp, publish, lost);
      if (!out) return;
      const tried = new Set(ok.map((r) => r.key));
      const refused = after.filter((r) => r.problem && tried.has(r.key));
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
          sent().length,
          refused.map((r) => r.file.name),
        ),
      );
      props.onDone(conn.source.id, out.artifact_id);
    } catch (err) {
      if (still()) setError(errorText(err));
    } finally {
      letGo();
      if (still()) setBusy(false);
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
      {over ? <Note tone="error">{over}</Note> : null}
      <View style={styles.list}>
        {rows.map((r) => (
          <UploadRow key={r.key} row={r} busy={busy} onRemove={() => remove(r.key)} />
        ))}
      </View>
      {ok.length ? <Field label="Name" value={title} onChangeText={setTyped} testID="upload-title" /> : null}
      {ok.length > 1 ? <Note>These files become one upload, so they stay together.</Note> : null}
      {saved === undefined || !targets.length ? null : targets.length === 1 && targets[0] && to && !asks && !chosen.asks ? (
        <Note testID="upload-to">{`To ${sourceWords(sources.list, targets[0])}`}</Note>
      ) : (
        <PlaceChoice label="To" places={targets} value={to} onChange={chosen.choose} asks={asks} keep={keep} onKeep={setKeep} />
      )}
      {ok.length ? (
        <>
          <SectionLabel inSheet>{`Who can read ${n > 1 ? "them" : "it"}`}</SectionLabel>
          <CellGroup>
            <SheetItem kind="radio" label="Only you" checked={who === "owner"} onPress={() => setChoice("owner")} />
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
      {!targets.length ? <Note tone="error">Sign in to a source first (⋯ in the library).</Note> : null}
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
});
