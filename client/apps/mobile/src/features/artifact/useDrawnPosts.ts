import { useEffect, useMemo, useRef, useState } from "react";
import type { PostView } from "@cadenza/app-transport/api";
import type { HostPost } from "../../lib/bridge";

/**
 * What the viewer draws: the version shown. A version never changes, so reading the artifact again must not draw it
 * again, which would restart a web page or a video. again draws it anew, so files that failed are asked for again, and so
 * does the source coming back when it was drawn without it.
 */
export function useDrawnPosts(shown: PostView | undefined, offline: boolean): { posts: HostPost[]; again: () => void } {
  const [attempt, setAttempt] = useState(0);
  const again = () => setAttempt((n) => n + 1);
  const posts = useMemo(
    () => (shown ? [{ id: shown.id, title: shown.title, summary_html: shown.summary_html, attachments: shown.attachments }] : []),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- a version never changes for an id; attempt draws it anew
    [shown?.id, attempt],
  );
  const without = useRef(offline);
  useEffect(() => {
    without.current = offline;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- how it was when these posts were drawn, not since
  }, [posts]);
  useEffect(() => {
    if (!offline && without.current) again();
  }, [offline]);
  return { posts, again };
}
