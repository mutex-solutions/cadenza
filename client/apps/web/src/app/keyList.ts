/** The lists the keys move in. */

/** A list the keys move in carries this attribute; with focus inside one, j and k belong to it. */
const KEY_LIST_ATTR = "data-keylist";

export function inKeyList(el: Element | null = document.activeElement): boolean {
  return !!el?.closest(`[${KEY_LIST_ATTR}]`);
}
