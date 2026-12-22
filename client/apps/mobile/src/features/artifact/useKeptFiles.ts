import { useCallback, useEffect, useMemo, useState } from "react";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { fileHints } from "../../lib/kept/files";
import { openKeptFile } from "../../native/shareFile";

/**
 * Reading without the source: the files of the version on screen are kept on the phone while the source answers,
 * and the viewer gets them, its own script and its parts from the phone when it doesn't. notKept names the files
 * that weren't saved, to say so while the source is out of reach.
 */
export function useKeptFiles(attachments: AttachmentView[] | undefined) {
  const { files, viewer } = useApp();
  const hints = useMemo(() => fileHints(attachments ?? []), [attachments]);
  const [notKept, setNotKept] = useState<string[]>([]);
  useEffect(() => {
    let live = true;
    void files
      .keep(hints)
      .then(() => files.notKept(hints))
      .then(
        (names) => live && setNotKept(names),
        () => undefined,
      );
    return () => {
      live = false;
    };
  }, [files, hints]);
  return {
    notKept,
    resolveFile: useCallback((sha256: string) => files.get(sha256, hints), [files, hints]),
    viewer: useCallback(() => viewer.get(), [viewer]),
    part: useCallback((name: string) => viewer.part(name), [viewer]),
    openKept: useCallback(
      async (sha256: string) => {
        const uri = await files.uri(sha256);
        if (uri) await openKeptFile(uri, hints[sha256]?.type ?? "application/octet-stream");
      },
      [files, hints],
    ),
  };
}
