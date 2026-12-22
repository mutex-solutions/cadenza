import { useCallback, useEffect, useMemo } from "react";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { fileHints } from "../../lib/kept/files";

/**
 * Reading without the source: the files of the version on screen are kept on the phone while the source answers,
 * and the viewer gets them, and its own script, from the phone when it doesn't.
 */
export function useKeptFiles(attachments: AttachmentView[] | undefined) {
  const { files, viewer } = useApp();
  const hints = useMemo(() => fileHints(attachments ?? []), [attachments]);
  useEffect(() => {
    void files.keep(hints);
  }, [files, hints]);
  return {
    resolveFile: useCallback((sha256: string) => files.get(sha256, hints), [files, hints]),
    viewer: useCallback(() => viewer.get(), [viewer]),
  };
}
