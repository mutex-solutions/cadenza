/** Give unused space back once doing so won't move a control under a finger, mouse or keyboard focus. */
import { useLayoutEffect, useRef, useState } from "react";

export function useQuietSpace(waiting: boolean) {
  const start = useRef<HTMLDivElement>(null);
  const [reserve, setReserve] = useState(waiting);
  if (waiting && !reserve) setReserve(true);
  useLayoutEffect(() => {
    const first = start.current;
    if (waiting || !reserve || !first) return;
    const dialog = first.closest('[role="dialog"]');
    if (!dialog) return;
    // A press anywhere keeps the whole sheet still. After it, only controls from this row on can move.
    const settle = () => {
      if (dialog.matches(":active")) return;
      const controls = dialog.querySelectorAll("button:hover, button:focus, input:focus, select:focus");
      for (const control of Array.from(controls)) {
        if (first.compareDocumentPosition(control) & Node.DOCUMENT_POSITION_FOLLOWING) return;
      }
      setReserve(false);
    };
    // Let the click and any transfer of focus finish before checking again.
    let frame = 0;
    const check = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(settle);
    };
    const events = ["pointerup", "pointercancel", "pointerout", "focusout"];
    for (const event of events) document.addEventListener(event, check, true);
    settle();
    return () => {
      cancelAnimationFrame(frame);
      for (const event of events) document.removeEventListener(event, check, true);
    };
  }, [waiting, reserve]);
  return { start, reserve };
}
