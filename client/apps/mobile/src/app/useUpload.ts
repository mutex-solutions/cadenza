import { useCallback, useEffect, useRef, useState } from "react";
import type { PendingUpload } from "../features/upload/UploadSheet";
import { sharedFiles } from "../native/sharedFiles";

/** Whether the phone handed over the same copies once more. A file it couldn't read has no copy to go by. */
const sameCopies = (a: PendingUpload, b: PendingUpload) =>
  a.files.length > 0 &&
  a.files.length === b.files.length &&
  !a.photos?.length &&
  !b.photos?.length &&
  a.files.every((f, i) => !f.problem && f.uri === b.files[i]?.uri);

/**
 * The files in the upload sheet. Each upload is known by its own object, so one that ends late never takes another
 * out of the sheet. Copies of files shared into the app are kept while they are in it, and deleted once they were
 * uploaded, the sheet was closed or other files took their place.
 */
export function useUpload() {
  const [upload, set] = useState<PendingUpload | null>(null);
  /** The same, for an upload that ends before the next render or after its screen went. */
  const latest = useRef(upload);
  const setUpload = useCallback((next: PendingUpload | null) => {
    if (next && latest.current && sameCopies(latest.current, next)) return;
    latest.current = next;
    set(next);
  }, []);
  const endUpload = useCallback(
    (ended: PendingUpload) => {
      if (latest.current && latest.current !== ended) return false;
      setUpload(null);
      return true;
    },
    [setUpload],
  );
  useEffect(() => (upload ? sharedFiles.hold(upload.files) : undefined), [upload]);
  useEffect(() => void sharedFiles.sweep(), []);
  return { upload, setUpload, endUpload };
}
