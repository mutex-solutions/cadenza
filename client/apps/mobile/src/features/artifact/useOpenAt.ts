import type { AddressPlace, PagePlace } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useEffect, useRef } from "react";

/** Opens the version and page a link names, once that version is here: a saved artifact may not have it yet. */
export function useOpenAt(
  at: AddressPlace | undefined,
  posts: PostView[],
  setRound: (postId: string) => void,
  goTo: (postId: string, place: PagePlace, how: "replace") => void,
) {
  const opened = useRef<AddressPlace>(undefined);
  useEffect(() => {
    if (!at || at === opened.current) return;
    const post = at.post ? posts.find((p) => p.id === at.post) : posts[posts.length - 1];
    if (!post) return;
    opened.current = at;
    if (at.post) setRound(post.id);
    if (at.place) goTo(post.id, at.place, "replace");
  }, [at, posts, setRound, goTo]);
}
