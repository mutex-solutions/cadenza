import { PlainError } from "@cadenza/app-transport";
import { useRef } from "react";
import { attachFiles, fileSize, notAdded, roomFor, uploadProblem } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";

/** Files attached to a canvas (photos become WebP); they publish with it, below its text. */
export function AttachedFiles({
  files,
  onChange,
  disabled,
}: {
  files: FileRef[];
  onChange: (files: FileRef[]) => void;
  disabled?: boolean;
}) {
  const { upload } = useServices();
  const input = useRef<HTMLInputElement>(null);
  const attach = useAction(async (picked: File[]) => {
    const bad = picked.map(uploadProblem).find(Boolean);
    const { fit: good, over } = roomFor(
      files.length,
      picked.filter((f) => !uploadProblem(f)),
    );
    const refs = await upload(good).catch((e: unknown) => {
      throw notAdded(e, good);
    });
    onChange(attachFiles(files, refs));
    if (bad || over) throw new PlainError([bad, over].filter(Boolean).join(" "));
  });

  return (
    <div className="cz-attached">
      {files.length > 0 && <div className="cz-lbl">Attached</div>}
      <ul className="cz-uplist">
        {files.map((f) => (
          <li key={f.sha256} className="ok">
            <b>{f.name}</b>
            <small>{fileSize(f.size)}</small>
            <button
              type="button"
              className="cz-link"
              disabled={disabled}
              onClick={() => onChange(files.filter((x) => x.sha256 !== f.sha256))}
            >
              Remove
            </button>
          </li>
        ))}
      </ul>
      <button type="button" className="cz-btn" disabled={disabled || attach.busy} onClick={() => input.current?.click()}>
        {attach.busy ? "Attaching…" : "Attach files"}
      </button>
      <input
        ref={input}
        type="file"
        multiple
        hidden
        disabled={disabled}
        aria-label="Attach files"
        onChange={(e) => {
          const picked = e.target.files ? [...e.target.files] : [];
          e.target.value = "";
          if (!disabled && picked.length) void attach.run(picked);
        }}
      />
      <ErrorText error={attach.error} />
    </div>
  );
}
