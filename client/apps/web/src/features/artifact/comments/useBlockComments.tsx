import { Suspense, useEffect, useRef, useState, type ReactNode } from "react";
import { commenting, draftSpot, moveSpotDraft, type CommentPlace } from "@cadenza/app-state";
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import type { CommentsHost, PostViewer } from "@cadenza/viewer";
import { lazy } from "../../../app/lazy.ts";
import { useAnswers } from "../cards/answers.ts";
import type { Notify } from "../notify.ts";
import { barBottom } from "../post/pagesHost.ts";
import type { AccessData } from "../useArtifactAccess.ts";
import { useCommentHint } from "./hint.ts";

const BlockComments = lazy(() => import("./BlockComments.tsx"));

/** The part whose comments are open, on the version it was pressed on. */
export type OpenPlace = CommentPlace & { postId: string };

/**
 * The comment buttons of the version on screen, and what a press on one opens. place is kept by the page: while it is
 * set, also while a spot is pointed at, no newer version takes the place of this one and the page's keys rest.
 */
export function useBlockComments({
  view,
  post,
  viewer,
  place,
  onPlace,
  access,
  agent,
  notify,
  viewsOnly = false,
}: {
  /** You can view somebody else's artifact: its comments are read, none is added. */
  viewsOnly?: boolean;
  view: ThreadView;
  post: PostView | undefined;
  viewer: PostViewer | null;
  place: OpenPlace | null;
  onPlace: (place: OpenPlace | null) => void;
  access: AccessData;
  agent: string;
  notify: Notify;
}): { buttons?: CommentsHost; dialog: ReactNode } {
  const may = commenting(view, post, viewsOnly);
  const hint = useCommentHint(view.thread.id, may === "write");
  const answers = useAnswers();
  const [pointing, setPointing] = useState(false);
  const pressed = useRef<HTMLElement>(null);
  // Another version was opened while a spot was pointed at: the place is not on it, and its words stay for that version.
  const gone = !!place && place.postId !== post?.id;
  useEffect(() => {
    if (gone) onPlace(null);
  }, [gone, onPlace]);
  if (!post || may === "none") return { dialog: null };

  const buttons: CommentsHost = {
    open: (at) => {
      hint.over();
      pressed.current = document.querySelector<HTMLElement>(".cz-comment:focus");
      onPlace({ ...at, postId: post.id });
    },
    readOnly: () => may === "read",
    hint: hint.show,
  };
  const point = async () => {
    if (!viewer || !place) return;
    setPointing(true);
    // What to do shows under the page's own bar.
    viewer.element.querySelector<HTMLElement>(".cz-pickbar")?.style.setProperty("top", `${barBottom()}px`);
    const spot = await viewer.pickSpot();
    // Closing the comments returns to the button they were opened with.
    pressed.current?.focus({ preventScroll: true });
    setPointing(false);
    if (!spot) return;
    // Also when it is on another part than the one the words were begun on.
    moveSpotDraft(answers, post.id, draftSpot(place), spot);
    onPlace({ ...place, spot });
  };
  const dialog = place && !gone && !pointing && (
    <Suspense fallback={null}>
      <BlockComments
        key={JSON.stringify(place)}
        place={place}
        post={post}
        posts={view.posts}
        replies={view.replies.filter((r) => r.post === post.id)}
        readOnly={may === "read"}
        access={access}
        agent={agent}
        notify={notify}
        onPoint={() => void point()}
        onClose={() => onPlace(null)}
      />
    </Suspense>
  );
  return { buttons, dialog };
}
