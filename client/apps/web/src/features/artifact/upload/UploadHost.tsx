import { Suspense, useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { S } from "@cadenza/strings";
import { lazy, LoadingBoundary } from "../../../app/lazy.ts";
import { useServices } from "../../../app/services.tsx";
import { keepPage } from "../../../app/staleChunks.ts";
import { onKeptDrawing, type KeptRequest } from "../drawing/keptRequests.ts";
import { lostDrops, takeEarlyDrops, tookFolder } from "./earlyFiles.ts";
import { onUploadRequest } from "./uploadRequests.ts";
import { useFileDrop } from "./useFileDrop.ts";

// The dialog loads on first use: the host sits in the shell, which must stay small.
const KeptDrawing = lazy(() => import("../drawing/KeptDrawing.tsx"));
const UploadDialog = lazy(() => import("./UploadDialog.tsx"));

/** In the dialog's place while it loads. That the server is away, the shared message says. */
function Waiting({ files }: { files: File[] }) {
  return createPortal(
    <div className="toast on" role="status">
      <span>{S.app.upload(files.length)}</span>
    </div>,
    document.getElementById("notices") ?? document.body,
  );
}

/**
 * Mounted once by the app shell: dropped, pasted or picked files open the upload dialog, a kept drawing its editor.
 * Files dropped while the dialog is open, or still loads, get one of their own after it. What is pasted then is the
 * dialog's: a name copied from a spreadsheet comes with a picture of it, and belongs in the Name field.
 */
export function UploadHost() {
  const { toaster } = useServices();
  const [{ nth, waiting }, setFiles] = useState<{ nth: number; waiting: File[][] }>({ nth: 0, waiting: [] });
  const files = waiting[0];
  const [drawing, setDrawing] = useState<KeptRequest>();
  const take = useCallback((f: File[]) => {
    keepPage();
    setFiles((s) => ({ ...s, waiting: [...s.waiting, f] }));
  }, []);
  const noFolders = useCallback(() => toaster.show(S.app.noFolders), [toaster]);
  const over = useFileDrop(take, !files, noFolders);
  useEffect(() => {
    takeEarlyDrops().forEach(take);
    if (tookFolder()) noFolders();
  }, [take, noFolders]);
  useEffect(() => {
    const lost = lostDrops();
    if (lost) toaster.show(S.app.notUploaded(lost));
  }, [toaster]);
  useEffect(() => onUploadRequest(take), [take]);
  useEffect(() => onKeptDrawing(setDrawing), []);
  // One closed while it still sends says so again when it is done: that must not close the next.
  const close = () => setFiles((s) => (s.nth === nth ? { nth: nth + 1, waiting: s.waiting.slice(1) } : s));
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
        <LoadingBoundary fallback={<Waiting files={files} />}>
          <UploadDialog key={nth} files={files} onClose={close} />
        </LoadingBoundary>
      )}
    </>
  );
}
