/** Takes an opened picture or video out of the app: into a folder of the phone, or to another app. */
import { useCallback, useMemo } from "react";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { fileHints, safeName } from "../../lib/kept/files";
import { downloadToShare, pickFolder, saveInto, shareFile } from "../../native/shareFile";

interface LocalFile {
  uri: string;
  name: string;
  type: string;
}

/**
 * resolve gives the server's link of a file, and copy the one the phone kept, which needs no connection. A link that
 * isn't the server's is a smaller stand-in, which nobody means to save.
 */
export function useFilesOut(
  attachments: AttachmentView[] | undefined,
  resolve: (sha256: string) => Promise<string>,
  copy?: (sha256: string) => Promise<LocalFile | undefined>,
) {
  const hints = useMemo(() => fileHints(attachments ?? []), [attachments]);
  const local = useCallback(
    async (sha256: string): Promise<LocalFile> => {
      const kept = await copy?.(sha256);
      if (kept) return kept;
      const url = await resolve(sha256);
      if (!/^https?:/i.test(url)) throw new Error("only a smaller copy is here");
      const name = safeName(hints[sha256]?.name);
      return { uri: await downloadToShare(url, name), name, type: hints[sha256]?.type ?? "application/octet-stream" };
    },
    [hints, resolve, copy],
  );
  return {
    /** "left" when no folder was picked. */
    saveFile: useCallback(
      async (sha256: string): Promise<"saved" | "left"> => {
        const folder = await pickFolder();
        if (!folder) return "left";
        const f = await local(sha256);
        await saveInto(folder, f.uri, f.name, f.type);
        return "saved";
      },
      [local],
    ),
    sendFile: useCallback(
      async (sha256: string): Promise<"sent"> => {
        const f = await local(sha256);
        await shareFile(f.uri, f.name, f.type);
        return "sent";
      },
      [local],
    ),
  };
}
