import { useEffect, useMemo, useState } from "react";
import { fileSize, uploadProblem, uploadTitle } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { FileRef, Machine } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import { Dialog } from "../ui/Dialog.tsx";
import { Radio } from "../ui/Radio.tsx";

type Who = "owner" | "machine" | "agents";

const fileCount = (n: number) => `${n} ${n === 1 ? "file" : "files"}`;

/**
 * The dialog's title says how it went (F-6): uploading, uploaded, or why not.
 * @internal Exported for its tests.
 */
export function uploadDialogTitle(picked: number, ok: number, done: boolean, failed: boolean): string {
  if (ok === 0) return picked === 1 ? "Can't upload this file" : "Can't upload these files";
  if (failed) return "Upload failed";
  if (!done) return `Uploading ${fileCount(ok)}`;
  return ok < picked ? `Uploaded ${ok} of ${fileCount(picked)}` : `Uploaded ${fileCount(ok)}`;
}

/**
 * Your upload (R1): the files start uploading at once, secrets and files
 * over the limit are left out with the reason; several files become one
 * upload. Done adds it with the chosen audience and opens it.
 */
export default function UploadDialog({ files, onClose }: { files: File[]; onClose: () => void }) {
  const { client, upload } = useServices();
  const checked = useMemo(() => files.map((f) => ({ file: f, problem: uploadProblem(f) })), [files]);
  const ok = checked.filter((c) => !c.problem).map((c) => c.file);
  const [title, setTitle] = useState(uploadTitle(ok.map((f) => f.name)));
  const [who, setWho] = useState<Who>("owner");
  const [machines, setMachines] = useState<Machine[]>([]);
  const [refs, setRefs] = useState<FileRef[] | null>(null);
  const retryId = useMemo(() => `web-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`, []);

  const send = useAction(async () => setRefs(await upload(ok)));
  useEffect(() => {
    if (ok.length) void send.run();
    void client.call("machines").then(
      (m) => setMachines(m.machines),
      () => undefined,
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps -- uploads once, for the files the dialog opened with
  }, []);

  const done = useAction(async () => {
    if (!refs) return;
    // The audience goes with the upload, so the artifact is never readable
    // by more than this from the moment it exists.
    const machine_id = who === "machine" ? machines[0]?.id : undefined;
    const audience = { rule: who, machine_id, hidden: false };
    try {
      const out = await client.call("artifact-upload", {
        body: { title: title.trim() || undefined, files: refs, retry_id: retryId, ...audience },
      });
      onClose();
      navigate(artifactPath(out.artifact_id));
    } catch (err) {
      if (err instanceof ApiError && err.kind === "conflict" && err.artifactId) {
        // The first attempt made the upload but its answer was lost; the
        // retry asked for another audience. Apply that choice to it and open it.
        await client.call("artifact-access-set", { params: { id: err.artifactId }, body: audience });
        onClose();
        navigate(artifactPath(err.artifactId));
        return;
      }
      throw err;
    }
  });

  return (
    <Dialog title={uploadDialogTitle(files.length, ok.length, !!refs, !!send.error)} onClose={onClose}>
      <ul className="cz-uplist">
        {checked.map(({ file, problem }) => (
          <li key={file.name + file.size} className={problem ? "bad" : refs ? "ok" : ""}>
            <b>{file.name}</b>
            <small>{problem ?? (refs ? `${fileSize(file.size)} · uploaded` : `${fileSize(file.size)} · uploading…`)}</small>
          </li>
        ))}
      </ul>
      {ok.length > 1 && (
        <label className="cz-lbl">
          Name
          <input className="cz-field" value={title} onChange={(e) => setTitle(e.target.value)} />
          <small className="cz-hint">These files become one upload, so they stay together.</small>
        </label>
      )}
      {ok.length > 0 ? (
        <>
          <div className="cz-lbl">Who can read {ok.length > 1 ? "them" : "it"}</div>
          <div className="cz-radios" role="radiogroup" aria-label={`Who can read ${ok.length > 1 ? "them" : "it"}`}>
            <Radio checked={who === "owner"} onPick={() => setWho("owner")} label="Only you, for now" />
            {machines[0] && <Radio checked={who === "machine"} onPick={() => setWho("machine")} label={`Agents on ${machines[0].name}`} />}
            <Radio checked={who === "agents"} onPick={() => setWho("agents")} label="All my agents" />
          </div>
        </>
      ) : (
        <p className="cz-hint">Nothing here can be uploaded.</p>
      )}
      <ErrorText error={send.error ?? done.error} />
      <button
        type="button"
        className="cz-btn primary wide"
        disabled={ok.length > 0 && (!refs || done.busy)}
        onClick={() => (ok.length ? void done.run() : onClose())}
      >
        {ok.length ? "Done" : "Close"}
      </button>
    </Dialog>
  );
}
