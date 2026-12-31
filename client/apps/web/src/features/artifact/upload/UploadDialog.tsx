import { useId, useEffect, useMemo, useState } from "react";
import { isDrawingFile, fileSize, onlyYouAudience, roomFor, uploadProblem, uploadTitle } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useFeature } from "../../../app/useFeature.ts";
import { ApiError, withStored } from "@cadenza/app-transport";
import type { FileRef, Machine } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import { Dialog } from "../ui/Dialog.tsx";
import { AlsoLinks } from "../../sharing/AlsoLinks.tsx";
import { Radio } from "../ui/Radio.tsx";
// The file list is styled here; the dialog also opens from the library, before any artifact page loaded it.
import "../artifact.css";

/** Who reads the upload: only you, all your agents, or the agents on one CLI (its id). */
type Who = "owner" | "agents" | { machine: string };

const fileCount = (n: number) => `${n} ${n === 1 ? "file" : "files"}`;

/**
 * The dialog's title says where it is: ready to upload, uploading, or why not.
 * @internal Exported for its tests.
 */
export function uploadDialogTitle(picked: number, ok: number, sending: boolean, failed: boolean): string {
  if (ok === 0) return picked === 1 ? "Can't upload this file" : "Can't upload these files";
  if (failed) return "Upload failed";
  if (sending) return `Uploading ${fileCount(ok)}`;
  return ok < picked ? `Upload ${ok} of ${fileCount(picked)}` : `Upload ${fileCount(ok)}`;
}

/**
 * Your upload: secrets and files over the limit are left out with the reason; several files become one upload.
 * Nothing is sent until Done, so closing the dialog uploads nothing.
 */
export default function UploadDialog({ files, onClose }: { files: File[]; onClose: () => void }) {
  const { client, library, upload } = useServices();
  const { fit: checked, over } = useMemo(() => {
    const rows = files.map((file) => ({ file, name: file.name, problem: uploadProblem(file) }));
    return roomFor(0, rows, (row) => (row.problem ? 0 : 1));
  }, [files]);
  const ok = checked.filter((c) => !c.problem).map((c) => c.file);
  const canDraw = useFeature("drawings", ok.length === 1 && ok.every(isDrawingFile));
  const box = useId();
  const [editable, setEditable] = useState(true);
  const [title, setTitle] = useState(uploadTitle(ok.map((f) => f.name)));
  const [who, setWho] = useState<Who>("owner");
  const [machines, setMachines] = useState<Machine[]>([]);
  // Kept after the files went up, so a Done that failed afterwards does not send them again.
  const [refs, setRefs] = useState<FileRef[] | null>(null);
  const [sending, setSending] = useState(false);
  const retryId = useMemo(() => `web-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`, []);

  useEffect(() => {
    void client.call("machines").then(
      (m) => setMachines(m.machines),
      () => undefined,
    );
  }, [client]);

  const done = useAction(async () => {
    const audience =
      who === "owner"
        ? onlyYouAudience
        : typeof who === "string"
          ? { rule: who, hidden: false }
          : { rule: "machine", machine_id: who.machine, hidden: false };
    if (canDraw && editable && ok[0]) {
      const { importDrawing } = await import("../drawing/importDrawing.ts");
      const result = await importDrawing(ok[0], upload);
      const out = await client.call("drawing-new", {
        body: { ...result, title: title.trim().normalize() || undefined, retry_id: retryId, ...audience },
      });
      library.returned(out.artifact_id);
      onClose();
      navigate(artifactPath(out.artifact_id));
      return;
    }
    let sent = refs;
    const bringUp = async () => {
      if (sent) return sent;
      setSending(true);
      try {
        sent = await upload(ok);
      } finally {
        setSending(false);
      }
      setRefs(sent);
      return sent;
    };
    const lost = () => setRefs((sent = null));
    // The audience goes with the upload, so the artifact is never readable by more than this from the moment it exists.
    try {
      const add = (files: FileRef[]) =>
        client.call("artifact-upload", {
          body: { title: title.trim().normalize() || undefined, files, retry_id: retryId, ...audience },
        });
      const out = await withStored(bringUp, add, lost);
      library.returned(out.artifact_id);
      onClose();
      navigate(artifactPath(out.artifact_id));
    } catch (err) {
      if (err instanceof ApiError && err.kind === "conflict" && err.artifactId) {
        // The first attempt made the upload but its answer was lost, and the retry asked for another audience.
        await client.call("artifact-access-set", { params: { id: err.artifactId }, body: audience });
        library.returned(err.artifactId);
        onClose();
        navigate(artifactPath(err.artifactId));
        return;
      }
      throw err;
    }
  });

  return (
    <Dialog title={uploadDialogTitle(files.length, ok.length, done.busy, !!done.error && !refs)} onClose={onClose}>
      {over && (
        <p className="error" role="alert">
          {over}
        </p>
      )}
      <ul className="cz-uplist">
        {checked.map(({ file, problem }) => (
          <li key={file.name + file.size} className={problem ? "bad" : refs ? "ok" : ""}>
            <b>{file.name}</b>
            <small>{problem ?? `${fileSize(file.size)}${refs ? " · uploaded" : sending ? " · uploading…" : ""}`}</small>
          </li>
        ))}
      </ul>
      {ok.length > 0 && (
        <label className="cz-lbl">
          Name
          <input className="cz-field" value={title} onChange={(e) => setTitle(e.target.value)} />
          {ok.length > 1 && <small className="cz-hint">These files become one upload, so they stay together.</small>}
        </label>
      )}
      {canDraw && (
        <div className="check-row">
          <input
            id={box}
            type="checkbox"
            checked={editable}
            onChange={(e) => setEditable(e.target.checked)}
            aria-describedby={`${box}-hint`}
          />
          <span>
            <label htmlFor={box}>{S.drawing.upload}</label>
            <small id={`${box}-hint`} className="cz-check-hint">
              {S.drawing.versions}
            </small>
          </span>
        </div>
      )}
      {ok.length > 0 ? (
        <>
          <div className="cz-lbl">Who can read {ok.length > 1 ? "them" : "it"}</div>
          <div className="cz-radios" role="radiogroup" aria-label={`Who can read ${ok.length > 1 ? "them" : "it"}`}>
            <Radio checked={who === "owner"} onPick={() => setWho("owner")} label="Only you" />
            {machines.map((m) => (
              <Radio
                key={m.id}
                checked={typeof who === "object" && who.machine === m.id}
                onPick={() => setWho({ machine: m.id })}
                label={`Agents on ${m.name}`}
              />
            ))}
            <Radio checked={who === "agents"} onPick={() => setWho("agents")} label="All my agents" />
          </div>
          <AlsoLinks about="artifact" className="cz-hint" />
        </>
      ) : (
        <p className="cz-hint">Nothing here can be uploaded.</p>
      )}
      <ErrorText error={done.error} />
      <button
        type="button"
        className="cz-btn primary wide"
        disabled={ok.length > 0 && done.busy}
        onClick={() => (ok.length ? void done.run() : onClose())}
      >
        {ok.length ? "Done" : "Close"}
      </button>
    </Dialog>
  );
}
