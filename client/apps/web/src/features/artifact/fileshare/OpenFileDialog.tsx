import { useEffect, useRef, useState } from "react";
import { cadenzaFile, haveLine } from "@cadenza/app-state";
import type { FileRef, OpenFileOutput } from "@cadenza/app-transport/api";
import { ErrorText, useAction, useOpeningClick } from "@cadenza/ui-web";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import { Dialog } from "../ui/Dialog.tsx";
import "../artifact.css";

/** + → Open a .cadenza file, read-only; from someone new it shows who sent what and asks first, and it says when you already have it. */
export function OpenFileDialog({ onClose }: { onClose: () => void }) {
  const { client, upload } = useServices();
  const [file, setFile] = useState<FileRef | null>(null);
  const [preview, setPreview] = useState<OpenFileOutput | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const show = (id: string) => {
    onClose();
    navigate(artifactPath(id));
  };
  const open = useAction(async (ref: FileRef, accept: boolean, check: boolean) => {
    const out = await client.call("artifact-file-open", { body: { file: ref, accept, check } });
    if (out.status === "opened" && out.artifact_id) return show(out.artifact_id);
    setFile(ref);
    setPreview(out);
  });
  const choose = useAction(async (files: File[]) => {
    open.setError(null);
    const picked = cadenzaFile(files);
    if (!picked) return;
    const [ref] = await upload([picked]);
    if (ref) await open.run(ref, false, true);
  });
  const busy = open.busy || choose.busy;
  const have = preview?.have;
  useOpeningClick(!!have); // Open it becomes Open
  // The button that had focus goes away, or turns off, as the file is read: the safe one takes it.
  const safe = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!busy && (!document.activeElement || document.activeElement === document.body)) safe.current?.focus();
  }, [busy, preview]);
  return (
    <Dialog title="Open a .cadenza file" onClose={onClose}>
      {have && file ? (
        <>
          <p className="cz-hint" role="alert">
            {haveLine(have, preview.version)}
          </p>
          <div className="cz-send two">
            <button type="button" className="cz-btn" disabled={busy} onClick={() => void open.run(file, true, false)}>
              Add anyway
            </button>
            <button type="button" className="cz-btn primary" onClick={() => show(have.artifact_id)} ref={safe}>
              Open
            </button>
          </div>
        </>
      ) : preview && file ? (
        <>
          <p className="cz-hint" role="alert">
            <b>{preview.sender.name}</b> <span className="mono">({preview.sender.fingerprint})</span> is new to you. They sent “
            <span className="cz-file-title">{preview.title}</span>” (v
            {preview.version}, {preview.files} {preview.files === 1 ? "file" : "files"}).
          </p>
          <div className="cz-send two">
            <button type="button" className="cz-btn" onClick={onClose} ref={safe}>
              Don't open
            </button>
            <button type="button" className="cz-btn primary" disabled={busy} onClick={() => void open.run(file, true, true)}>
              Open it
            </button>
          </div>
        </>
      ) : (
        <>
          {/* A real button, so Tab reaches it and Enter or Space opens the picker; the hidden input never takes focus. */}
          <button type="button" className="cz-btn wide" disabled={busy} onClick={() => picker.current?.click()} ref={safe} data-autofocus>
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
