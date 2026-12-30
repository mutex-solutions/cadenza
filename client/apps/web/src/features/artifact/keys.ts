/** Reading-pane shortcuts: keys belong to the artifact only while focus is not in the sidebar or library list. */
export function inReadingPane(target: EventTarget | null = document.activeElement): boolean {
  const inSidebar = (el: Element | null) => !!(el && el.closest(".sidebar, .lib-list"));
  const t = target instanceof Element ? target : null;
  const a = document.activeElement instanceof Element ? document.activeElement : null;
  return !inSidebar(t) && !inSidebar(a);
}

const OPEN = ".cz-ask:not(.answered), .cz-ask.again";
const FIELDS = "[role=radio][aria-checked=true], [role=radio], textarea, input, button:not(:disabled)";

/** The cards where an agent still asks, the one focus is in first. */
function openCards(root: ParentNode): HTMLElement[] {
  const cards = [...root.querySelectorAll<HTMLElement>(OPEN)];
  const at = cards.findIndex((c) => c.contains(document.activeElement));
  return at > 0 ? [...cards.slice(at), ...cards.slice(0, at)] : cards;
}

function focusCard(card: HTMLElement): void {
  card.scrollIntoView?.({ block: "center" });
  for (const sel of FIELDS.split(", ")) {
    const el = card.querySelector<HTMLElement>(sel);
    if (el) return el.focus({ preventScroll: true });
  }
}

/** r: focuses the card where the agent asks; again, the next one. Returns false when nothing asks. */
export function focusRequest(root: ParentNode = document): boolean {
  const cards = openCards(root);
  const [first, second] = cards;
  if (!first) return false;
  focusCard(first.contains(document.activeElement) ? (second ?? first) : first);
  return true;
}

/** Focus is in a card that is answered or waits: a second press must not land on another card, say an approval. */
function inDoneCard(): boolean {
  const card = document.activeElement?.closest(".cz-ask");
  return !!card && !card.matches(OPEN);
}

/**
 * Presses the button a card shows this key on (a Approve or Allow, n Don't allow or Reject, c Request changes, q Add to queue): in the card
 * focus is in, else in the first that has one. Only a choice takes focus, so Enter sends. Returns false when no card takes the key.
 */
export function pressRequest(key: string, root: ParentNode = document): boolean {
  if (inDoneCard()) return false;
  for (const card of openCards(root)) {
    const button = card.querySelector<HTMLButtonElement>(`button[aria-keyshortcuts~="${key}"]`);
    if (!button) continue;
    // One that is off never lets the key press another card's button instead.
    if (button.disabled) return false;
    button.click();
    if (button.matches("[role=radio]")) button.focus();
    return true;
  }
  return false;
}

/** a with nothing to approve: goes to the answers of the first question. Returns false when nothing asks. */
export function focusAnswers(root: ParentNode = document): boolean {
  const card = openCards(root).find((c) => c.querySelector("[role=radio], textarea"));
  if (!card) return false;
  focusCard(card);
  return true;
}

/** 1 to 9: picks that answer and leaves focus on it, so enter sends. Returns false when no question has it. */
export function pickAnswer(n: number, root: ParentNode = document): boolean {
  for (const card of openCards(root)) {
    const choice = card.querySelectorAll<HTMLElement>("[role=radio]")[n - 1];
    if (!choice) continue;
    choice.click();
    choice.focus();
    return true;
  }
  return false;
}

/** Presses a button of a paged post's bar: Contents, or the arrow named `label`. Returns false when no post has pages. */
export function pressPageButton(label: string, root: ParentNode = document): boolean {
  const buttons = [...root.querySelectorAll<HTMLButtonElement>(".cz-pagebar:not([hidden]) button")];
  const button = buttons.find((b) => (b.getAttribute("aria-label") ?? b.textContent) === label);
  if (!button) return false;
  if (!button.disabled) button.click();
  return true;
}
