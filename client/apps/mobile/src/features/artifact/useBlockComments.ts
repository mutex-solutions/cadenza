import { useEffect, useMemo, useRef, type RefObject } from "react";
import { begunSpot, commenting, headingCounts, moveSpotDraft, type CommentPlace } from "@cadenza/app-state";
import type { PostView, Spot, ThreadView } from "@cadenza/app-transport/api";
import { jsCall } from "../../lib/bridge";
import type { HostComments } from "../../lib/hostComments";
import type { CommentTarget } from "./CommentSheet";
import { useWordsStore } from "./useWords";

/**
 * The comment buttons of the version on screen: what the page draws, the sheet a tap on one opens (comment), and the spot
 * the person points at from there (setPicking: on which version).
 */
export function useBlockComments(
  view: ThreadView | undefined,
  shown: PostView | undefined,
  comment: CommentTarget | null,
  open: (target: CommentTarget) => void,
  setPicking: (postId: string | null) => void,
  /** You can only view somebody else's artifact: its comments are read, none is added. */
  { viewsOnly, shared }: { viewsOnly: boolean; shared: boolean },
) {
  const store = useWordsStore();
  const from = useRef<CommentTarget>(null);
  const pick =
    shown && !viewsOnly
      ? (at: CommentTarget | null) => {
          from.current = at;
          setPicking(shown.id);
        }
      : undefined;
  const may = view ? commenting(view, shown, viewsOnly, shared) : "none";
  const postId = shown?.id;
  const replies = view?.replies;
  const comments = useMemo<HostComments | undefined>(
    () => (postId && replies && may !== "none" ? { postId, write: may === "write", counts: headingCounts(replies, postId) } : undefined),
    [postId, replies, may],
  );
  const onComment = (on: string, place: CommentPlace) => {
    open({ postId: on, ...place, ...(place.spot ? { spot: begunSpot(store.read, on, place.spot) } : {}) });
  };
  const onSpot = (postId: string, spot: Spot | null) => {
    setPicking(null);
    const begun = from.current;
    from.current = null;
    if (!spot) return;
    // The words come along, also when the spot is on another part than the one they were begun on.
    if (begun?.spot && begun.postId === postId) moveSpotDraft(store, postId, begun.spot, spot);
    open({ postId, spot });
  };
  return {
    page: { comments, onComment, onSpot },
    sheet: { replies, readOnly: may === "read", onPoint: pick && (() => pick(comment)) },
    /** Comment on a part, from the menu: a spot is pointed at first. */
    pickPart: pick && (() => pick(null)),
  };
}

/** Tells the page about its comment buttons, before it draws the post they are on. */
export function usePageComments(
  web: RefObject<{ injectJavaScript: (js: string) => void } | null>,
  page: { ready: boolean; loads: number },
  comments: HostComments | undefined,
): void {
  const { ready, loads } = page;
  const sent = useRef<{ loads: number; script: string }>(undefined);
  useEffect(() => {
    if (!ready || !comments) return;
    const script = jsCall("comments", comments);
    if (sent.current?.loads === loads && sent.current.script === script) return;
    sent.current = { loads, script };
    web.current?.injectJavaScript(script);
  }, [web, ready, loads, comments]);
}
