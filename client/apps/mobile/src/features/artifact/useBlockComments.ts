import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { commenting, headingCounts, moveSpotDraft, type CommentPlace } from "@cadenza/app-state";
import type { PostView, Spot, ThreadView } from "@cadenza/app-transport/api";
import { jsCall } from "../../lib/bridge";
import type { HostComments } from "../../lib/hostComments";
import { loadChoice, saveChoice } from "../../lib/prefs";
import { STORE_KEYS } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";
import type { CommentTarget } from "./CommentSheet";
import { useWordsStore } from "./useWords";

/**
 * Whether the first comment button says "Comment": on the first artifact somebody can comment on, while it stays open
 * and until a button is tapped (over).
 */
function useCommentHint(able: boolean): { hint: boolean; over: () => void } {
  const [hint, setHint] = useState(false);
  useEffect(() => {
    if (!able) return;
    let live = true;
    void loadChoice(secureStore, STORE_KEYS.commentHint, "new", ["new", "seen"]).then((was) => {
      if (!live || was === "seen") return;
      setHint(true);
      saveChoice(secureStore, STORE_KEYS.commentHint, "seen");
    });
    return () => {
      live = false;
    };
  }, [able]);
  return { hint, over: useCallback(() => setHint(false), []) };
}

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
  viewsOnly = false,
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
  const may = view ? commenting(view, shown, viewsOnly) : "none";
  const { hint, over } = useCommentHint(may === "write");
  const postId = shown?.id;
  const replies = view?.replies;
  const comments = useMemo<HostComments | undefined>(
    () =>
      postId && replies && may !== "none" ? { postId, write: may === "write", hint, counts: headingCounts(replies, postId) } : undefined,
    [postId, replies, may, hint],
  );
  const onComment = (on: string, place: CommentPlace) => {
    over();
    open({ postId: on, ...place });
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
  useEffect(() => {
    if (ready && comments) web.current?.injectJavaScript(jsCall("comments", comments));
  }, [web, ready, loads, comments]);
}
