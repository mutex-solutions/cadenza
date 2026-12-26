import { useEffect, useLayoutEffect, useRef } from "react";
import { beforeLeaving, useStep } from "../../app/router.tsx";

/** Where somebody was in a section when a row led to a page of its own ("Open-source licences", "Server admin"). */
let left: { path: string; y: number; height: number } | undefined;

/** A section opens at its top, and Back from such a page returns to the row that led there. Returns the ref of the section's pane. */
export function useKeepPlace(section: string | undefined) {
  const pane = useRef<HTMLDivElement>(null);
  const step = useStep();
  useLayoutEffect(() => {
    const el = pane.current;
    if (!section || !el) return;
    const at = step && left?.path === location.pathname ? left : undefined;
    left = undefined;
    // What is above the row loads again and pushes it to where it was: until then the pane keeps its height.
    el.style.minHeight = at ? `${at.height}px` : "";
    el.style.overflowAnchor = at ? "none" : "";
    window.scrollTo?.(0, at?.y ?? 0);
  }, [section, step]);
  useEffect(
    () =>
      beforeLeaving(() => {
        left = { path: location.pathname, y: window.scrollY, height: pane.current?.offsetHeight ?? 0 };
      }),
    [],
  );
  return pane;
}
