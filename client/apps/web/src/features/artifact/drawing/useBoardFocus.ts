import { useEffect, useRef } from "react";

/** The board hears its keys only while it has the focus. resume: a choice about kept changes stands before it. */
export function useBoardFocus(resume: boolean) {
  const board = useRef<HTMLDivElement>(null);
  const toBoard = () => board.current?.querySelector<HTMLElement>(".excalidraw-container")?.focus();
  const resumed = useRef(false);
  useEffect(() => {
    // The pressed choice is gone, and the focus with it.
    if (resumed.current && !resume && document.activeElement === document.body) toBoard();
    resumed.current = resume;
  }, [resume]);
  return { board, toBoard };
}
