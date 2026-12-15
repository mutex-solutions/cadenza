import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { onUploadRequest } from "./uploadRequests.ts";
import { useFileDrop } from "./useFileDrop.ts";

// The dialog loads on first use: the host sits in the shell, which must stay small.
const UploadDialog = lazy(() => import("./UploadDialog.tsx"));

/**
 * Mounted once by the app shell: drop or paste files anywhere, or pick them
 * from the + menu, and the upload dialog opens (plan §5.2, §5.7).
 */
export function UploadHost() {
  const [files, setFiles] = useState<File[] | null>(null);
  const take = useCallback((f: File[]) => setFiles((cur) => cur ?? f), []);
  const over = useFileDrop(take, files === null);
  useEffect(() => onUploadRequest(take), [take]);
  return (
    <>
      {over && (
        <div className="cz-drop" aria-hidden="true">
          Drop to upload
        </div>
      )}
      {files && (
        <Suspense fallback={null}>
          <UploadDialog files={files} onClose={() => setFiles(null)} />
        </Suspense>
      )}
    </>
  );
}
