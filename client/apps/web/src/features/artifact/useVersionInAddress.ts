import { useCallback, useEffect, useRef } from "react";
import { postPages } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { nameVersion, postInAddress } from "./post/pagesHost.ts";

/**
 * Keeps the version on screen and the address together: an address that names a version opens on it, Back and Forward
 * return to the one their entry names, and the address names the version on screen however it came there (another
 * version has other pages). Returns what a version tab does.
 */
export function useVersionInAddress(view: ThreadView | undefined, round: number, pick: (postId?: string) => void): (at: number) => void {
  const posts = view?.posts;
  const nameRound = useCallback(
    (at: number) => {
      const post = posts?.[at];
      if (post) nameVersion({ id: post.id, paged: postPages(post).length > 0 }, posts[posts.length - 1]?.id);
    },
    [posts],
  );
  const shown = posts?.[round]?.id;
  const wasShown = useRef<string>(undefined);
  useEffect(() => {
    if (wasShown.current && shown !== wasShown.current) nameRound(round);
    wasShown.current = shown;
  }, [shown, round, nameRound]);
  useEffect(() => {
    const onPop = () => pick(postInAddress(location.search));
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, [pick]);
  const loaded = !!view;
  useEffect(() => {
    const asked = loaded ? postInAddress(location.search) : undefined;
    if (asked) pick(asked);
  }, [loaded, pick]);
  return (at) => {
    nameRound(at);
    pick(posts?.[at]?.id);
  };
}
