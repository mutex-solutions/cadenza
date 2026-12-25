/** Asks before a copy leaves your library, when its own page's link asked for it: an address alone changes nothing. */
import { useEffect, useState } from "react";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { Confirm, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

interface Props {
  id: string;
  /** The copy as the page lists it. The list isn't everything: it ends somewhere, and shows one copy of each original. */
  listed: { title?: string } | undefined;
  onRemove: (copy: { id: string; title?: string }, failed: (e: unknown) => void) => Promise<void>;
  onClose: () => void;
}

export function RemoveDialog({ id, listed, onRemove, onClose }: Props) {
  const { client } = useServices();
  const [found, setFound] = useState(listed);
  const [error, setError] = useState<unknown>(null);
  useEffect(() => {
    if (found) return;
    let live = true;
    // The title alone: opening the copy would tell its sender.
    client.call("shared-title", { params: { id } }).then(
      (copy) => live && setFound(copy),
      (e: unknown) => live && setError(e),
    );
    return () => {
      live = false;
    };
  }, [client, id, found]);
  if (error instanceof ApiError && error.status === 404)
    return (
      <p className="set-box" role="status">
        {S.sharing.removeGone}
      </p>
    );
  if (!found) return <ErrorText error={error} />;
  const { title } = found;
  return (
    <Confirm
      title={S.sharing.removeTitle(title ?? "")}
      confirmLabel={S.sharing.remove}
      onClose={onClose}
      onConfirm={() =>
        onRemove({ id, title }, (e) => {
          throw e;
        })
      }
    >
      <p>{S.sharing.removeHint}.</p>
    </Confirm>
  );
}
