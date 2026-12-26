/** The host page's part for a finger that comes down: whether something under it goes sideways (modules/cadenza-sideways). */
export const SIDEWAYS_SCRIPT = `
  // x and y are on the glass; zoomed in, the glass shows only a part of the page, larger.
  function sideways(x, y) {
    var seen = window.visualViewport;
    if (seen) { x = seen.offsetLeft + x / seen.scale; y = seen.offsetTop + y / seen.scale; }
    for (var el = document.elementFromPoint(x, y); el && el !== root; el = el.parentElement) {
      // What a web page or a player does with a finger can't be seen from here. An opened picture has every finger itself.
      if (/^(iframe|video)$/i.test(el.tagName) || el.type === "range" || el.matches(PICTURE)) return true;
      if (el.scrollWidth > el.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(el).overflowX)) return true;
    }
    return false;
  }`;
