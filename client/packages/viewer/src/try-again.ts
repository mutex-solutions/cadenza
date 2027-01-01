// A file that didn't load is asked for again, by a new link: once by itself, once each time the host says that the server
// is back, and when somebody presses Try again. One the server refused waits for that press.
import { PICTURES } from "@cadenza/strings";
import type { FileRef } from "@cadenza/app-transport/api";
import { h, viewerNote } from "./dom.ts";
import type { Ctx } from "./types.ts";

/** How long after a failure a file is asked for again, where nobody knows that the server is away (ms). */
const WAIT_MS = 5_000;
/** Each file waits up to this much longer, by chance: a server that is back isn't asked for all of them at once (ms). */
const SPREAD_MS = 8_000;

/** The files on their way or missing, each with what the server being back means for it. */
const missed = new Set<() => void>();

/** Asks again for the files that didn't load, for a host that knows when the server answers again. */
export function loadMissed(): void {
  for (const back of [...missed]) back();
}

/** Whether asking again can't help: the server said no, or the drawing itself is what is wrong. */
function isFinal(e: unknown): boolean {
  const { name, status = 0 } = (e ?? {}) as { name?: string; status?: number };
  return name === "DrawingError" || (status >= 400 && status < 500 && status !== 408 && status !== 429);
}

/** A file's link; again: a new one, not the one the host remembers. */
export const linkOf = ({ opts }: Ctx, f: FileRef, again: boolean): Promise<string> =>
  again ? opts.resolveFile(f.sha256, f.name, true) : opts.resolveFile(f.sha256, f.name);

/**
 * Gets what a file shows and hands it to show, once. fail hears of each failure, with the way to ask again now: that
 * doesn't wait for a try that hangs.
 */
export function keepTrying<T>(
  ctx: Ctx,
  get: (again: boolean) => Promise<T>,
  show: (got: T) => void,
  fail?: (e: unknown, again: () => void) => void,
): void {
  let over = false;
  let loading = false;
  /** The one try after a short wait is used up. */
  let waited = false;
  let turn = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  /** The server is back, and this file's turn is still to come. */
  let due = false;
  const away = () => !!ctx.opts.away?.();
  const end = () => {
    over = true;
    clearTimeout(timer);
    missed.delete(back);
  };
  const askLater = (ms: number) => {
    clearTimeout(timer);
    timer = setTimeout(
      () => {
        due = false;
        // Known to be away by then: it is asked for when the server is back.
        if (!away()) void ask(true);
      },
      ms + Math.random() * SPREAD_MS,
    );
  };
  const ask = async (again: boolean) => {
    clearTimeout(timer);
    due = false;
    missed.add(back);
    const mine = ++turn;
    loading = true;
    let here = false;
    try {
      const got = await get(again);
      if (over) return;
      here = true;
      show(got);
      end();
    } catch (e) {
      if (over || mine !== turn) return;
      loading = false;
      // What came and can't be shown stays so, too.
      if (here || isFinal(e)) missed.delete(back);
      else if (!waited && !away()) {
        waited = true;
        askLater(WAIT_MS);
      }
      fail?.(e, () => void ask(true));
    }
  };
  // A try that hangs since before may still come; when it doesn't, there is another.
  const back = () => {
    if (loading) waited = false;
    else if (!due) {
      due = waited = true;
      askLater(0);
    }
  };
  ctx.cleanups.push(end);
  void ask(false);
}

/** The sentence that stands in for what el holds (its content) while its file is missing, with Try again beside it. */
export function missingNote(ctx: Ctx, el: HTMLElement, content: HTMLElement[], f: FileRef, what: string) {
  const { doc } = ctx;
  const sentence = `Can't load this ${what} right now.`;
  const note = viewerNote(doc, sentence, "cz-unavailable");
  note.setAttribute("role", "status");
  const button = h(doc, "button", {
    class: "cz-button",
    text: PICTURES.tryAgain,
    attrs: { type: "button", "aria-label": `${PICTURES.tryAgain}: ${f.name}` },
  });
  const box = h(doc, "div", { class: "cz-lost", attrs: { lang: "en" } }, note, button);
  let press: (() => void) | undefined;
  button.addEventListener("click", () => {
    const again = press;
    if (!again) return;
    press = undefined;
    // The button stays, so the focus does too.
    note.textContent = PICTURES.loading;
    again();
  });
  return {
    show(again: () => void): void {
      press = again;
      note.textContent = sentence;
      if (box.parentNode) return;
      content[0]?.before(box);
      for (const part of content) part.remove();
    },
    /** Puts the content back; the focus goes from the button to el, which then says which file it holds. */
    clear(): void {
      if (!box.parentNode) return;
      const held = doc.activeElement === button;
      box.replaceWith(...content);
      if (!held) return;
      el.tabIndex = -1;
      el.setAttribute("role", "group");
      el.setAttribute("aria-label", f.name);
      el.focus({ preventScroll: true });
    },
  };
}
