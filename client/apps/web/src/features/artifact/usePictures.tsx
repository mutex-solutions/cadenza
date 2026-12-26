/** What the artifact's page does for a picture that is open over it. */
import { useCallback, useEffect, useMemo, useRef, useState, type ComponentProps } from "react";
import type { Spot } from "@cadenza/app-transport/api";
import { backCloses } from "@cadenza/viewer";
import { CommentDialog } from "./CommentDialog.tsx";

export interface Pictures {
  onOpen: (open: boolean) => void;
  /** Asks for the words of a comment on a spot; settles once they are sent or left. Missing where nobody would read it. */
  comment?: (postId: string, spot: Spot) => Promise<void>;
}

/** The end of the screen away from the spot just marked, for the words about it. */
function awayFromSpot(): "top" | "bottom" {
  const spot = document.querySelector(".cz-over .cz-new")?.getBoundingClientRect();
  return spot && spot.top + spot.height / 2 > window.innerHeight / 2 ? "top" : "bottom";
}

/** Whether a picture is open, and the dialog for a comment on it, which opens on top. */
export function usePictures(viewsOnly: boolean) {
  const [open, setOpen] = useState(false);
  const [asked, setAsked] = useState<{ postId: string; spot: Spot; edge: "top" | "bottom" }>();
  /** Ends the comment that is written; without one there is nothing to end. */
  const end = useRef<() => void>(undefined);
  const heard = useMemo<Required<Pictures>>(
    () => ({
      onOpen: setOpen,
      comment: (postId, spot) =>
        new Promise((resolve) => {
          const close = () => {
            end.current = undefined;
            setAsked(undefined);
            void stepGone();
            resolve();
          };
          // Back leaves the words before the picture under them.
          const stepGone = backCloses(close);
          end.current = close;
          setAsked({ postId, spot, edge: awayFromSpot() });
        }),
    }),
    [],
  );
  useEffect(() => () => end.current?.(), []);
  useEffect(() => {
    if (viewsOnly && asked) end.current?.();
  }, [viewsOnly, asked]);
  const quiet = useMemo<Pictures>(() => ({ onOpen: setOpen }), []);
  const busy = open || !!asked;
  const [wanted, setWanted] = useState(0);
  const [attempt, setAttempt] = useState(0);
  if (!busy && attempt !== wanted) setAttempt(wanted);
  const redraw = useCallback(() => setWanted((n) => n + 1), []);
  return {
    /** A new version must not take the place of the one it is on. */
    busy,
    /** Goes up after redraw, which has the posts drawn anew: once no picture of theirs is open. */
    attempt,
    redraw,
    host: (someoneReads: boolean): Pictures => (someoneReads ? heard : quiet),
    dialog: (props: Omit<ComponentProps<typeof CommentDialog>, "post" | "spot" | "edge" | "onClose">) => {
      const post = props.posts.find((p) => p.id === asked?.postId);
      if (viewsOnly || !asked || !post) return null;
      return <CommentDialog {...props} post={post} spot={asked.spot} edge={asked.edge} onClose={() => end.current?.()} />;
    },
  };
}
