import { useRef, useState } from "react";
import { cadenzaFile } from "@cadenza/app-state";
import type { FileRef, OpenFileOutput } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import { Dialog } from "../ui/Dialog.tsx";

/** + → Open a .cadenza file, read-only; from someone new it shows who sent what and asks first. */
export function OpenFileDialog({ onClose }: { onClose: () => void }) {
  const { client, upload } = useServices();
  const [file, setFile] = useState<FileRef | null>(null);
  const [preview, setPreview] = useState<OpenFileOutput | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const open = useAction(async (ref: FileRef, accept: boolean) => {
    const out = await client.call("artifact-file-open", { body: { file: ref, accept } });
    if (out.status === "opened" && out.artifact_id) {
      onClose();
      navigate(artifactPath(out.artifact_id));
      return;
    }
    setFile(ref);
    setPreview(out);
  });
  const choose = useAction(async (files: File[]) => {
    open.setError(null);
    const picked = cadenzaFile(files);
    if (!picked) return;
    const [ref] = await upload([picked]);
    if (ref) await open.run(ref, false);
  });
  const busy = open.busy || choose.busy;
  return (
    <Dialog title="Open a .cadenza file" onClose={onClose}>
      {preview && file ? (
        <>
          <p className="cz-hint" role="alert">
            <b>{preview.sender.name}</b> <span className="mono">({preview.sender.fingerprint})</span> is new to you. They sent “
            {preview.title}” (v
            {preview.version}, {preview.files} {preview.files === 1 ? "file" : "files"}).
          </p>
          <div className="cz-send two">
            <button type="button" className="cz-btn" onClick={onClose} data-autofocus>
              Don't open
            </button>
            <button type="button" className="cz-btn primary" disabled={busy} onClick={() => void open.run(file, true)}>
              Open it
            </button>
          </div>
        </>
      ) : (
        <>
          {/* A real button, so Tab reaches it and Enter or Space opens the picker; the hidden input never takes focus. */}
          <button type="button" className="cz-btn wide" disabled={busy} onClick={() => picker.current?.click()} data-autofocus>
            {busy ? "Opening…" : "Choose a file"}
          </button>
          <input
            ref={picker}
            type="file"
            accept=".cadenza"
            hidden
            disabled={busy}
            onChange={(e) => {
              if (e.target.files?.length) void choose.run(Array.from(e.target.files));
              e.target.value = "";
            }}
          />
        </>
      )}
      <ErrorText error={open.error ?? choose.error} />
    </Dialog>
  );
}
