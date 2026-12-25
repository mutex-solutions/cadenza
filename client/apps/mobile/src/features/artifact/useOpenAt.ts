import type { AddressPlace, PagePlace } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useEffect, useRef } from "react";

/**
 * Opens the version and page a link names, once that version is here: a saved artifact may not have it yet. A number
 * is the version to open with.
 */
export function useOpenAt(
  at: AddressPlace | number | undefined,
  posts: PostView[],
  setRound: (postId: string) => void,
  goTo: (postId: string, place: PagePlace, how: "replace") => void,
) {
  const opened = useRef<AddressPlace | number>(undefined);
  useEffect(() => {
    if (!at || at === opened.current) return;
    const named = typeof at === "number" ? posts.find((p) => p.seq === at) : posts.find((p) => p.id === at.post);
    const post = named ?? (typeof at !== "number" && !at.post ? posts[posts.length - 1] : undefined);
    if (!post) return;
    opened.current = at;
    if (named) setRound(post.id);
    if (typeof at === "number") return;
    if (at.place) goTo(post.id, at.place, "replace");
  }, [at, posts, setRound, goTo]);
}
