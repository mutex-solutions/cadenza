import { Suspense, useCallback, useEffect, useState } from "react";
import { lazy } from "../../../app/lazy.ts";
import { keepPage } from "../../../app/staleChunks.ts";
import { onUploadRequest } from "./uploadRequests.ts";
import { useFileDrop } from "./useFileDrop.ts";

// The dialog loads on first use: the host sits in the shell, which must stay small.
const UploadDialog = lazy(() => import("./UploadDialog.tsx"));

/** Mounted once by the app shell: dropped, pasted or picked files open the upload dialog. */
export function UploadHost() {
  const [files, setFiles] = useState<File[] | null>(null);
  const take = useCallback((f: File[]) => {
    keepPage();
    setFiles((cur) => cur ?? f);
  }, []);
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
