import { useEffect, useState } from "react";
import { olderVersion, putBackWords, putVersionBack, whenServerSays } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** Under the version tabs while an earlier version shows: puts it back as a new version, on a server that can. */
export function PutBack({
  view,
  postId,
  readOnly = false,
  onDone,
  onRefused,
}: {
  view: ThreadView;
  postId?: string;
  /** Yours only to read: it says that this is an earlier version, and offers nothing. */
  readOnly?: boolean;
  /** What to tell the person, and the new version's post. */
  onDone: (text: string, postId: string) => void;
  /** Something may have changed meanwhile. */
  onRefused: () => void;
}) {
  const { client } = useServices();
  const older = olderVersion(view, postId);
  const [can, setCan] = useState(false);
  const asks = !!older && !readOnly;
  useEffect(() => (asks ? whenServerSays(client, "put-back", setCan) : undefined), [client, asks]);
  const put = useAction(async (v: NonNullable<typeof older>) => {
    try {
      const out = await putVersionBack(client, v);
      onDone(putBackWords.done(v), out.post_id);
    } catch (e) {
      onRefused();
      throw e;
    }
  });
  const { setError } = put;
  useEffect(() => setError(null), [postId, setError]);
  if (!older) return null;
  return (
    <div className="cz-older">
      <span>{putBackWords.older}</span>
      {can && !readOnly && (
        <button type="button" className="cz-link" disabled={put.busy} onClick={() => void put.run(older)}>
          {putBackWords.action}
        </button>
      )}
      <ErrorText error={put.error} />
    </div>
  );
}
