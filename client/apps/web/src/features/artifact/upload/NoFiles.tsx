import { useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { S } from "@cadenza/strings";
import { ToastView, Toaster } from "@cadenza/ui-web";
import { lostDrops, startEarlyDrops, stopEarlyDrops, takeEarlyDrops } from "./earlyFiles.ts";
import { useFileDrop } from "./useFileDrop.ts";

/**
 * On a page that takes no files: one dropped there doesn't open in the page's place, and a message says that it isn't
 * uploaded. keep: the library may come next in this page, and offers what was dropped before the app had loaded.
 */
export function NoFiles({ keep = false }: { keep?: boolean }) {
  // Its own: what the app has to say to somebody signed in doesn't show here.
  const [toaster] = useState(() => new Toaster());
  // The place for messages comes onto the page together with the first screen: this is on the page, so that place is too.
  const [here, setHere] = useState<Element | null>(null);
  const say = useCallback((n: number) => void (n && toaster.show(S.app.notUploaded(n))), [toaster]);
  useFileDrop(
    useCallback((files: File[]) => say(files.length), [say]),
    false,
  );
  useEffect(() => {
    stopEarlyDrops();
    return startEarlyDrops;
  }, []);
  // Said once the message has its place, so that a screen reader hears it too.
  useEffect(() => {
    if (here) say(lostDrops() + (keep ? 0 : takeEarlyDrops().flat().length));
  }, [here, keep, say]);
  return (
    <>
      <span ref={setHere} hidden />
      {here && createPortal(<ToastView toaster={toaster} />, document.getElementById("notices") ?? document.body)}
    </>
  );
}
