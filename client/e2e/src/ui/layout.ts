// Measure painted lines, not element heights: a label can wrap inside a button of fixed height.
export function layoutProblems(): string[] {
  const problems = new Set<string>();
  const root = document.querySelector<HTMLElement>('[role="dialog"], dialog[open]') ?? document.body;
  const width = document.documentElement.clientWidth;
  const describe = (el: Element) => el.className || el.tagName;
  for (const el of [document.documentElement, ...Array.from(root.querySelectorAll("main, .side-list, .dlg-b, .set-cells")), root]) {
    if (el.scrollWidth > el.clientWidth + 1) problems.add(`horizontal overflow in ${describe(el)}`);
  }
  for (const list of Array.from(root.querySelectorAll("ul, ol"))) {
    // Lists in an artifact's authored content are meant to have bullets.
    if (list.closest(".cz-body, .cz-ask-q") || !list.getClientRects().length) continue;
    const style = getComputedStyle(list);
    if (style.listStyleType !== "none" || parseFloat(style.paddingInlineStart) >= 40) {
      problems.add(`list markers or indent in ${describe(list)}`);
    }
  }

  type Line = { node: Node; left: number; right: number; top: number; bottom: number; text: string };
  const lines: Line[] = [];
  const buttons = new Map<Element, Line>();
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const el = node.parentElement!;
    const text = node.textContent?.trim().slice(0, 38);
    if (
      !text ||
      el.closest("script, style, svg, option, .sr-only") ||
      !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })
    )
      continue;
    range.selectNodeContents(node);
    const card = el.closest(".card, .cz-ask, .cz-dest, .share-req, .set-cells, .set-box, [role=dialog]");
    const button = el.closest("button, [role=button]");
    for (const rect of Array.from(range.getClientRects())) {
      // The range includes text hidden by an ellipsis or a scrolling sidebar.
      let { left, right, top, bottom } = rect;
      for (let box: Element | null = el; box; box = box.parentElement) {
        const style = getComputedStyle(box);
        if (style.overflowX === "visible" && style.overflowY === "visible") continue;
        const clip = box.getBoundingClientRect();
        left = Math.max(left, clip.left);
        right = Math.min(right, clip.right);
        top = Math.max(top, clip.top);
        bottom = Math.min(bottom, clip.bottom);
      }
      if (right - left <= 1 || bottom - top <= 1) continue;
      const line = { node, left, right, top, bottom, text };
      if (left < 4) problems.add(`viewport edge: ${text}`);
      if (card && left - card.getBoundingClientRect().left < 4) problems.add(`card edge in ${describe(card)}: ${text}`);
      if (button && width <= 480 && !el.closest("small, .set-sub, .adm-tag, .skin-b.tf .spec, [aria-hidden=true]")) {
        const first = buttons.get(button);
        if (!first) buttons.set(button, line);
        else if (top >= first.bottom || bottom <= first.top) problems.add(`wrapped button: ${first.text}`);
      }
      for (const prev of lines) {
        if (
          node !== prev.node &&
          Math.min(right, prev.right) - Math.max(left, prev.left) > 2 &&
          Math.min(bottom, prev.bottom) - Math.max(top, prev.top) > 2
        ) {
          problems.add(`overlap: ${prev.text} / ${text}`);
        }
      }
      lines.push(line);
    }
  }
  return [...problems];
}
