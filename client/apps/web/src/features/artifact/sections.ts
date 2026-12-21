/**
 * ]] and [[: the stops of an artifact from top to bottom: its title, each card where an agent asks, then every
 * heading of the body and every file that has none. A jump puts the stop under the header and gives it focus.
 */
const STOPS = "h1, h2, h3, h4, section.cz-ask, section.cz-attachment";
const HEADINGS = "h1, h2, h3, h4";

// Marks the stop a jump landed on, so its focus ring shows.
const STOP_ATTR = "data-keystop";

const GAP = 16;

function stops(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(STOPS)].filter((el) => {
    if (el.closest(".sr-only, [hidden], [role=dialog]")) return false;
    if (el.matches("section.cz-attachment")) return !el.querySelector(HEADINGS);
    return el.tagName === "SECTION" || !el.closest(".cz-ask");
  });
}

/** Where the sticky header ends: a stop sits just under it. */
function line(): number {
  const bar = document.querySelector(".page-h, .back-bar");
  return (bar?.getBoundingClientRect().bottom ?? 0) + GAP;
}

function onScreen(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect();
  return r.bottom > 0 && r.top < window.innerHeight;
}

function pick(all: HTMLElement[], dir: 1 | -1): HTMLElement | undefined {
  const active = document.activeElement;
  const at = all.findIndex((el) => el === active || el.contains(active));
  // From the stop that has focus while it is still in view; after scrolling away, from what is on screen.
  if (at >= 0 && onScreen(all[at] as HTMLElement)) return all[at + dir];
  const edge = line();
  return dir > 0
    ? all.find((el) => el.getBoundingClientRect().top > edge + 4)
    : all.findLast((el) => el.getBoundingClientRect().top < edge - 4);
}

/** Moves to the next or previous stop. Returns false when the artifact has none. */
export function jumpSection(root: HTMLElement | null, dir: 1 | -1): boolean {
  const all = root ? stops(root) : [];
  if (!all.length) return false;
  const to = pick(all, dir);
  if (!to) return true;
  if (!to.hasAttribute("tabindex")) to.tabIndex = -1;
  to.setAttribute(STOP_ATTR, "");
  to.focus({ preventScroll: true });
  window.scrollTo?.({ top: window.scrollY + to.getBoundingClientRect().top - line(), behavior: "instant" });
  return true;
}
