import { Suspense, useCallback, useEffect, useState } from "react";
import { lazy } from "../../../app/lazy.ts";
import { keepPage } from "../../../app/staleChunks.ts";
import { onKeptDrawing, type KeptRequest } from "../drawing/keptRequests.ts";
import { onUploadRequest } from "./uploadRequests.ts";
import { useFileDrop } from "./useFileDrop.ts";

// The dialog loads on first use: the host sits in the shell, which must stay small.
const KeptDrawing = lazy(() => import("../drawing/KeptDrawing.tsx"));
const UploadDialog = lazy(() => import("./UploadDialog.tsx"));

/** Mounted once by the app shell: dropped, pasted or picked files open the upload dialog, a kept drawing its editor. */
export function UploadHost() {
  const [files, setFiles] = useState<File[] | null>(null);
  const [drawing, setDrawing] = useState<KeptRequest>();
  const take = useCallback((f: File[]) => {
    keepPage();
    setFiles((cur) => cur ?? f);
  }, []);
  const over = useFileDrop(take, files === null);
  useEffect(() => onUploadRequest(take), [take]);
  useEffect(() => onKeptDrawing(setDrawing), []);
  return (
    <>
      {over && (
        <div className="cz-drop" aria-hidden="true">
          Drop to upload
        </div>
      )}
      {drawing && (
        <Suspense fallback={null}>
          <KeptDrawing drawing={drawing} onClose={() => setDrawing(undefined)} />
        </Suspense>
      )}
      {files && (
        <Suspense fallback={null}>
          <UploadDialog files={files} onClose={() => setFiles(null)} />
        </Suspense>
      )}
    </>
  );
}
