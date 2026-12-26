import { useEffect, useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import type { KeptFiles } from "../../lib/kept/files";

const NONE: Record<string, string> = {};

/** The note's attached images as data: links by file name (of: the note, when it is somebody else's), for the editor's page, which reaches no network. */
export function usePictures(
  kept: Pick<KeptFiles, "picture"> | undefined,
  files: readonly FileRef[],
  of?: string,
  version?: number,
): Record<string, string> {
  const [urls, setUrls] = useState(NONE);
  const images = files.filter((f) => f.type.startsWith("image/"));
  const key = images.map((f) => `${f.sha256}/${f.name}`).join("\n");
  useEffect(() => {
    if (!kept || !images.length) return setUrls(NONE);
    let live = true;
    void Promise.all(images.map(async (f) => [f.name, await kept.picture(f, of).catch(() => undefined)] as const)).then(
      (all) => live && setUrls(Object.fromEntries(all.flatMap(([name, url]) => (url ? [[name, url]] : [])))),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key names the images
  }, [kept, key, of, version]);
  return urls;
}
