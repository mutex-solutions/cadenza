// Measure painted lines, not element heights: a label can wrap inside a button of fixed height.
export function layoutProblems(): string[] {
  const problems = new Set<string>();
  const root = document.querySelector<HTMLElement>('[role="dialog"], dialog[open]') ?? document.body;
  const width = document.documentElement.clientWidth;
  const describe = (el: Element) => el.className || el.tagName;
  for (const el of [document.documentElement, ...Array.from(root.querySelectorAll("main, .side-list, .dlg-b, .set-cells")), root]) {
    if (el.scrollWidth > el.clientWidth + 1) problems.add(`horizontal overflow in ${describe(el)}`);
  }
  // The first alternative needs room below the sign-in form, even with a silent live region between them.
  const submit = root.querySelector(".auth-in > .form .btn[type=submit]");
  const alternative = root.querySelector(".auth-in > .form ~ .linkbtn");
  if (submit && alternative && alternative.getBoundingClientRect().top - submit.getBoundingClientRect().bottom < 4) {
    problems.add("no gap below the sign-in form");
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
      if (button && width <= 480 && !el.closest("small, .waits, .set-sub, .set-tx, .skin-b.tf .spec, [aria-hidden=true]")) {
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

// The app resets <button> to bare text and leaves fields to the browser; a class or a parent's rule puts the look
// back. A control that only the resets reach reads as loose text or a grey box. Runs in the page, so it is whole.
export function controlProblems(): string[] {
  const problems = new Set<string>();
  const root = document.querySelector<HTMLElement>('[role="dialog"], dialog[open]') ?? document.body;
  const rules: CSSStyleRule[] = [];
  const collect = (list: CSSRuleList) => {
    for (const r of Array.from(list)) {
      if (r instanceof CSSStyleRule) rules.push(r);
      else if (r instanceof CSSMediaRule) {
        if (matchMedia(r.conditionText).matches) collect(r.cssRules);
      } else if (r instanceof CSSGroupingRule) collect(r.cssRules);
    }
  };
  for (const sheet of Array.from(document.styleSheets)) {
    try {
      collect(sheet.cssRules);
    } catch {
      // A cross-origin sheet: not ours.
    }
  }
  const reset = /^(\*|[a-z]+)?(::?[a-z-]+)*$/i;
  // Cuts a selector list at its own commas only: one inside :not(a, b), a quoted value or an escape is part of a selector.
  const selectors = (list: string) => {
    const found = [""];
    let depth = 0;
    let quote = "";
    for (const c of list.match(/\\.|./gsu) ?? []) {
      if (quote) quote = c === quote ? "" : quote;
      else if (c === '"' || c === "'") quote = c;
      else if (c === "(" || c === "[") depth++;
      else if (c === ")" || c === "]") depth--;
      if (c === "," && !depth && !quote) found.push("");
      else found[found.length - 1] += c;
    }
    return found.map((sel) => sel.trim());
  };
  const styled = (el: Element) =>
    el.hasAttribute("style") || rules.some((r) => selectors(r.selectorText).some((sel) => !reset.test(sel) && el.matches(sel)));
  const shown = (el: Element) => el.checkVisibility({ opacityProperty: true, visibilityProperty: true }) && !el.closest(".cz-body");
  for (const b of Array.from(root.querySelectorAll("button"))) {
    const text = b.textContent?.trim();
    if (text && shown(b) && !styled(b)) problems.add(`unstyled button: ${text.slice(0, 38)}`);
  }
  const typed = "input:not([type=checkbox], [type=radio], [type=hidden], [type=file]), textarea, select";
  for (const f of Array.from(root.querySelectorAll<HTMLInputElement>(typed))) {
    if (!shown(f)) continue;
    const label = f.labels?.[0];
    const name = label?.textContent?.trim().slice(0, 38) || f.getAttribute("aria-label") || f.id || f.tagName;
    if (!styled(f)) problems.add(`unstyled field: ${name}`);
    // A settings row puts its label on the left and the control on the right, like a switch.
    if (label && shown(label) && !label.contains(f) && !f.closest(".set-cell, .cell")) {
      const l = label.getBoundingClientRect();
      const r = f.getBoundingClientRect();
      if (l.right <= r.left + 1 && l.bottom > r.top + 2 && l.top < r.bottom - 2) problems.add(`label beside field: ${name}`);
    }
  }
  return [...problems];
}
