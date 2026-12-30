/** Share: what it reads and follows while it is open, and which of its two forms this server can do. */
import { sourceNames } from "../sources/sourceNames.ts";
import { useCallback, useEffect, useRef, useState } from "react";
import { watchShareCopies, type ShareCopies, type ShareCopiesWatch, type ShareSource } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSharing } from "./original/useSharing.ts";
import { WhoView } from "./original/WhoView.tsx";
import { OldShare } from "./OldShare.tsx";
import { OwnLink } from "./OwnLink.tsx";
import type { Shared } from "./shared.ts";
import { ShareSheet } from "./ShareSheet.tsx";
import "./sharing.css";

export function ShareDialog({ onClose, ...props }: Omit<Shared, "reload" | "put"> & { onClose: () => void }) {
  // Read once: a version that arrives while the dialog is open changes neither what is given nor what it says about it.
  // Which agents read it can come later than the dialog, and change.
  const [about] = useState(props);
  const { client, source, sources, sync } = useServices();
  const [data, setData] = useState<ShareCopies | null>(null);
  const [error, setError] = useState<unknown>(null);
  const watch = useRef<ShareCopiesWatch>(undefined);
  const reload = useCallback(() => void watch.current?.reload(), []);
  const put = useCallback((copy: SentCopy) => watch.current?.put(copy), []);
  const { id, title, link } = about;
  const sharing = useSharing(id);
  const { first } = sharing;
  useEffect(() => {
    const current = watchShareCopies(
      { client, id, onChange: sync.onChange, firstSharing: sources.getState().homeMode === "public" || source ? undefined : first.current },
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
  }, [client, id, sync, first, sources, source]);
  const here: ShareSource = {
    name: sourceNames(sources.getState()).name(source?.id ?? "") ?? source?.name ?? sources.getState().homeName,
    url: source?.url ?? location.origin,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  const what = { ...about, agents: props.agents, reload, put };
  const own = sharing.data;
  // Somebody it is shared with sees who else is in, and gives nothing.
  if (own && own.role !== "owner")
    return (
      <Dialog className="share-dlg share-sheet share-came" title={S.shareOriginal.who} onClose={onClose}>
        <WhoView data={own} what={what} />
      </Dialog>
    );
  const old = data?.pages ? undefined : data;
  // One picture from the start: the tab Share would push the others aside if it came later.
  const known = own !== undefined || !!sharing.error;
  if (data?.pages && known) return <ShareSheet what={what} here={here} data={data} sharing={sharing} error={error} onClose={onClose} />;
  return (
    <Dialog
      className={`share-dlg share-sheet${old ? "" : " share-first has-share share-wait"}`}
      title={what.showPeople ? S.shareOriginal.who : old ? `Share “${title}”` : title}
      onClose={onClose}
    >
      {old ? (
        <OldShare what={what} here={here} data={old} />
      ) : (
        <>
          {!error && <p className="cz-hint">Loading…</p>}
          <ErrorText error={error} onRetry={reload} />
          {/* It needs none of the answers. */}
          {!!error && !what.showPeople && <OwnLink link={link} here={here} />}
        </>
      )}
      {old && <ErrorText error={error} />}
    </Dialog>
  );
}
