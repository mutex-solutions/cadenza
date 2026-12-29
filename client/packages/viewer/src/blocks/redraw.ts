/** Charts and diagrams hold the colors they were drawn with: they are drawn again when the look around them changes. */
import { whenVisible } from "../dom.ts";
import { textScale } from "../theme-colors.ts";
import type { Ctx } from "../types.ts";

/** Everything of the look a drawing takes: its colors, its font and the size of the text. */
function lookAround(el: HTMLElement): string {
  const css = el.ownerDocument.defaultView?.getComputedStyle(el);
  if (!css) return "";
  const names = ["text", "muted", "line", "surface", "bg", "accent", "a1", "a2", "a3", "good", "bad", "warn"];
  return [css.color, css.fontFamily, css.colorScheme, textScale(el), ...names.map((n) => css.getPropertyValue(`--cz-${n}`))].join("|");
}

/** Draws into `canvas`, and again after each change of the look, once it is on the screen. */
export async function drawInLook(ctx: Ctx, canvas: HTMLElement, draw: () => Promise<void>, signal?: AbortSignal): Promise<void> {
  let drawnIn = lookAround(canvas);
  await draw();
  const view = ctx.doc.defaultView;
  // The phone draws them again itself (apps/mobile/src/lib/hostLook.ts).
  if (signal?.aborted || !ctx.opts.followsLook || !view) return;
  let waits = false;
  let gone = false;
  const again = async () => {
    const now = lookAround(canvas);
    if (gone || now === drawnIn) {
      waits = false;
      return;
    }
    drawnIn = now;
    // Its room stays while it is empty, or the page would move.
    canvas.style.minHeight = `${canvas.offsetHeight}px`;
    await draw().catch(() => undefined);
    canvas.style.minHeight = "";
    waits = false;
    changed(); // meanwhile, maybe
  };
  const changed = () => {
    if (waits || gone || lookAround(canvas) === drawnIn) return;
    waits = true;
    whenVisible(ctx, canvas, () => void again());
  };
  const seen = new view.MutationObserver(changed);
  seen.observe(ctx.doc.documentElement, { attributes: true });
  const dark = view.matchMedia?.("(prefers-color-scheme: dark)");
  dark?.addEventListener?.("change", changed);
  ctx.cleanups.push(() => {
    gone = true;
    seen.disconnect();
    dark?.removeEventListener?.("change", changed);
  });
  changed();
}
