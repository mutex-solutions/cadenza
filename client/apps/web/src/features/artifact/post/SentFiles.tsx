import { useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { fileKind } from "@cadenza/app-state";
import { downloadFile } from "@cadenza/viewer";
import { useServices } from "../../../app/services.tsx";

/** The files that went with a comment or an answer; a press gets one. */
export function SentFiles({ files }: { files?: FileRef[] }) {
  const { resolveFile } = useServices();
  const [failed, setFailed] = useState<string>();
  if (!files?.length) return null;
  const open = async (sha: string, name: string) => {
    setFailed(undefined);
    try {
      downloadFile(document, await resolveFile(sha, name), name);
    } catch {
      setFailed(name);
    }
  };
  return (
    <div className="reply-files">
      {files.map((f) => (
        <button key={f.sha256} type="button" className="reply-file" onClick={() => void open(f.sha256, f.name)}>
          <span className="reply-file-kind" aria-hidden="true">
            {fileKind(f).slice(0, 4)}
          </span>
          <span className="reply-file-name">{f.name}</span>
        </button>
      ))}
      {failed && (
        <span className="reply-file-no" role="alert">
          {failed} can't be opened right now. Try again later.
        </span>
      )}
    </div>
  );
}
