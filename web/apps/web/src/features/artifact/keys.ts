import { useEffect, useRef } from "react";

/** True when a key press belongs to a field, a dialog or a menu, or has a modifier: single-key shortcuts leave it alone. */
function isTyping(e: KeyboardEvent): boolean {
  if (e.ctrlKey || e.metaKey || e.altKey) return true;
  const t = e.target as HTMLElement | null;
  return !!t?.closest?.("input, textarea, select, [contenteditable], [role=dialog], [role=menu]");
}

/**
 * Single-key shortcuts while reading an artifact (plan §5.6: a approve, c
 * comment, y n allow or not, r the request). Until the app's key registry
 * lands (ADR-0009) each card registers its own.
 */
export function useKeys(map: Record<string, (() => void) | undefined>, on = true): void {
  const latest = useRef(map);
  useEffect(() => {
    latest.current = map;
  });
  useEffect(() => {
    if (!on) return;
    const onKey = (e: KeyboardEvent) => {
      if (isTyping(e)) return;
      const f = latest.current[e.key];
      if (f) {
        e.preventDefault();
        f();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [on]);
}

/**
 * r: puts you in the card where the agent asks (the mock's "r the request"):
 * its first choice, or its first control. Returns false when nothing asks.
 */
export function focusRequest(root: ParentNode = document): boolean {
  const card = root.querySelector<HTMLElement>(".cz-ask:not(.answered)");
  if (!card) return false;
  card.scrollIntoView?.({ block: "center" });
  card.querySelector<HTMLElement>("[role=radio], button, textarea, input")?.focus({ preventScroll: true });
  return true;
}
