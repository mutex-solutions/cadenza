/** Share: what it reads and follows while it is open, and which of its two forms this server can do. */
import { useCallback, useEffect, useRef, useState } from "react";
import { watchShareCopies, type ShareCopies, type ShareCopiesWatch, type ShareSource } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { shareTabPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { OldShare } from "./OldShare.tsx";
import { OwnLink } from "./OwnLink.tsx";
import type { Shared } from "./shared.ts";
import { ShareSheet } from "./ShareSheet.tsx";
import "./sharing.css";

export function ShareDialog({ onClose, ...props }: Omit<Shared, "reload" | "put"> & { onClose: () => void }) {
  // Read once: a version that arrives while the dialog is open changes neither what is given nor what it says about it.
  const [about] = useState(props);
  const { client, source, sources, sync } = useServices();
  const [data, setData] = useState<ShareCopies | null>(null);
  const [error, setError] = useState<unknown>(null);
  const watch = useRef<ShareCopiesWatch>(undefined);
  const reload = useCallback(() => void watch.current?.reload(), []);
  const put = useCallback((copy: SentCopy) => watch.current?.put(copy), []);
  const { id, title, link } = about;
  useEffect(() => {
    const current = watchShareCopies(
      { client, id, onChange: sync.onChange },
      {
        loaded: (data) => {
          setData(data);
          setError(null);
        },
        failed: setError,
      },
    );
    watch.current = current;
    return current.stop;
  }, [client, id, sync]);
  const here: ShareSource = {
    name: source?.name ?? sources.getState().homeName,
    url: source?.url ?? location.origin,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  const what = { ...about, reload, put };
  if (data?.pages) return <ShareSheet what={what} here={here} data={data} error={error} onClose={onClose} />;
  return (
    <Dialog className="share-dlg share-sheet" title={data ? `Share “${title}”` : title} onClose={onClose}>
      {data ? (
        <OldShare what={what} here={here} data={data} />
      ) : (
        <>
          {!error && <p className="cz-hint">Loading…</p>}
          <ErrorText error={error} />
          {/* It needs none of the answers. */}
          {(!!error || shareTabPref.get() === "copy") && <OwnLink link={link} here={here} />}
        </>
      )}
      {data && <ErrorText error={error} />}
    </Dialog>
  );
}
