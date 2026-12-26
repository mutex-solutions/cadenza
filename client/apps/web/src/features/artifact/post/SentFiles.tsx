import { useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { downloadFile } from "@cadenza/viewer";
import { useServices } from "../../../app/services.tsx";

/** The files that went with a comment or an answer; a press gets one. */
export function SentFiles({ files }: { files?: FileRef[] }) {
  const { resolveFile } = useServices();
  const [failed, setFailed] = useState(false);
  if (!files?.length) return null;
  const open = async (sha: string, name: string) => {
    setFailed(false);
    try {
      downloadFile(document, await resolveFile(sha, name), name);
    } catch {
      setFailed(true);
    }
  };
  return (
    <div className="reply-files">
      {failed && <span role="alert">File unavailable. Try again later.</span>}
      {files.map((f) => (
        <button key={f.sha256} type="button" className="ghost small" onClick={() => void open(f.sha256, f.name)}>
          {f.name}
        </button>
      ))}
    </div>
  );
}
