// The preview of a text file scrolls by itself and wraps its lines, so another width moves every line in it.

/** Keeps the text you scrolled to at the top of the box when its width changes; at the end, the end. Returns a stop. */
export function keepLine(box: HTMLElement): () => void {
  const doc = box.ownerDocument;
  const win = doc.defaultView as (Window & typeof globalThis) | null;
  const text = box.firstChild as Text | null;
  if (!text || !win || typeof win.ResizeObserver !== "function") return () => undefined;
  const range = doc.createRange();
  const last = text.data.trimEnd().length - 1;
  /** The box of the character at i, or of the next one that isn't a space: a line break has no place of its own. */
  const charAt = (i: number) => {
    while (i < last && /\s/.test(text.data[i] as string)) i++;
    range.setStart(text, i);
    range.setEnd(text, i + 1);
    return range.getBoundingClientRect();
  };
  const fromTop = (i: number) => charAt(i).top - box.getBoundingClientRect().top;

  let width = box.clientWidth;
  let mine = 0;
  let at: "top" | "end" | { char: number; y: number } = "top";
  const onScroll = () => {
    const room = box.scrollHeight - box.clientHeight;
    // Its own scrolling, or all of it shows: the text you scrolled to is still the one.
    // Another width already: the new layout moved it, before the observer hears of the width.
    if (box.scrollTop === mine || room <= 0 || box.clientWidth !== width) return;
    mine = -1;
    if (box.scrollTop <= 0) at = "top";
    else if (room - box.scrollTop < 2) at = "end";
    else {
      const edge = box.getBoundingClientRect().top + 1;
      let [low, high] = [0, last];
      while (low < high) {
        const mid = (low + high) >> 1;
        if (charAt(mid).bottom > edge) high = mid;
        else low = mid + 1;
      }
      at = { char: low, y: fromTop(low) };
    }
  };
  const observer = new win.ResizeObserver(() => {
    if (box.clientWidth === width || box.clientWidth === 0) return;
    width = box.clientWidth;
    if (at === "top") return;
    box.scrollTop = at === "end" ? box.scrollHeight : box.scrollTop + fromTop(at.char) - at.y;
    mine = box.scrollTop;
  });
  observer.observe(box);
  box.addEventListener("scroll", onScroll, { passive: true });
  return () => {
    observer.disconnect();
    box.removeEventListener("scroll", onScroll);
  };
}
