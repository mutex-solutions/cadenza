/** Before the first share: how much people will see, and whether a password or key seems to be in it. It forbids nothing. */
import { useEffect, useState } from "react";
import { firstShareWords, neverShared } from "@cadenza/app-state";
import type { ArtifactSharing, FirstShare } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";

type First = FirstShare | "failed" | undefined;

/** What the check says; undefined while it looks, when nothing may go out yet. */
export function useFirstShare(id: string, data: ArtifactSharing) {
  // The last link can close while this is open. Once shown, keep the warning in place through the first send.
  const [isFirst, setFirstTime] = useState(false);
  if (!isFirst && !data.taken_down && neverShared(data)) setFirstTime(true);
  const { client } = useServices();
  const [first, setFirst] = useState<First>();
  useEffect(() => {
    if (!isFirst) return;
    let live = true;
    client.call("first-share", { params: { id } }).then(
      (f) => live && setFirst(f),
      () => live && setFirst("failed"),
    );
    return () => {
      live = false;
    };
  }, [client, id, isFirst]);
  return { first, isFirst };
}

export function FirstShareNote({ first, kind, onLook }: { first: First; kind?: string; onLook: () => void }) {
  const { lead, all, check, warn } = firstShareWords(first, kind);
  return (
    <div className="share-note">
      <p>
        <b>{lead}</b> {all}
      </p>
      <p role="status" data-warn={warn ? "" : undefined}>
        {check}
      </p>
      <Button variant="link" onClick={onLook}>
        {S.shareOriginal.look}
      </Button>
    </div>
  );
}
