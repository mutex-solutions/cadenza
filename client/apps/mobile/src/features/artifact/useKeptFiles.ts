import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { useSourceAway } from "../../app/useWhenBack";
import { useApp } from "../../context";
import { fileHints } from "../../lib/kept/files";
import { openLocalFile } from "../../native/shareFile";

/** The page asks for its files over some seconds when the source is back: by then most have come, and are saved in one go (ms). */
const SETTLE_MS = 8_000;
/** And up to this much later, by chance: not every phone asks at once. */
const SPREAD_MS = 8_000;

/**
 * Reading without the source: the files of the version on screen are kept on the phone while the source answers,
 * and the viewer gets them, its own script and its parts from the phone when it doesn't. notKept names the files
 * that weren't saved, to say so on the artifact; those are tried once more, a while after the source answers again.
 * of: the artifact they are in, when it is somebody else's.
 */
export function useKeptFiles(attachments: AttachmentView[] | undefined, of?: string) {
  const { files, viewer } = useApp();
  const hints = useMemo(() => fileHints(attachments ?? [], of), [attachments, of]);
  const [notKept, setNotKept] = useState<string[]>([]);
  const away = useSourceAway();
  /** Tries the missing ones again in a while: once, however often it is called until then. */
  const later = useRef(() => {});
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const save = (...again: [true?]) =>
      void files
        .keep(hints, ...again)
        .then(() => files.notKept(hints))
        .then(
          (names) => {
            if (live) setNotKept((last) => (last.length === names.length && last.every((name, i) => name === names[i]) ? last : names));
          },
          () => undefined,
        );
    save();
    later.current = () => {
      timer ??= setTimeout(
        () => {
          timer = undefined;
          save(true);
        },
        SETTLE_MS + Math.random() * SPREAD_MS,
      );
    };
    return () => {
      live = false;
      clearTimeout(timer);
      later.current = () => {};
    };
  }, [files, hints]);
  const was = useRef(away);
  useEffect(() => {
    if (was.current && !away) later.current();
    was.current = away;
  }, [away]);
  return {
    notKept,
    away,
    resolveFile: useCallback(
      async (sha256: string, again?: boolean) => {
        if (!again) return files.get(sha256, hints);
        const url = await files.get(sha256, hints, true);
        // The source answers, though nobody may have known that it was away.
        later.current();
        return url;
      },
      [files, hints],
    ),
    viewer: useCallback(() => viewer.get(), [viewer]),
    part: useCallback((name: string) => viewer.part(name), [viewer]),
    openKept: useCallback(
      async (sha256: string) => {
        const file = await files.copy(sha256, hints);
        if (file) await openLocalFile(file.uri, file.name, file.type);
      },
      [files, hints],
    ),
    copyKept: useCallback((sha256: string) => files.copy(sha256, hints), [files, hints]),
    readKept: useCallback((sha256: string) => files.text(sha256, hints), [files, hints]),
  };
}
