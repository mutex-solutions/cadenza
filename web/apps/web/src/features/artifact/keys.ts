/**
 * Reading-pane shortcuts: keys belong to the artifact only while focus is
 * not in the sidebar or library list.
 */
export function inReadingPane(target: EventTarget | null = document.activeElement): boolean {
  const el = target instanceof Element ? target : document.activeElement;
  return !(el instanceof Element && el.closest(".sidebar, .lib-list"));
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
