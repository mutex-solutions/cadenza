/** Decorate only the viewer's prose, never raw markup or a lookup result. This does not grant access. */
import { mentionPattern, wordGoesOn } from "@cadenza/app-state";
import type { SharedWith } from "@cadenza/app-transport/api";

const prose = '.post-summary, .post-body [data-block="text"] .cz-md, .post-body [data-block="table"] .cz-table, .cz-reply-mention';
const word = new RegExp(mentionPattern, "gu");
const more = new RegExp(wordGoesOn, "u");

const inline = "a,abbr,b,cite,code,del,em,font,i,ins,kbd,mark,q,s,samp,small,span,strike,strong,sub,sup,tt,u,var,wbr";

/** Whether the word at the end of node goes on in the next mark or tag: the reader sees @ma and a bold i as @mai. */
function goesOn(node: Node): boolean {
  let seen = "";
  let at: Node | null = node;
  while (at) {
    while (at && !at.nextSibling) at = at.parentElement?.matches(inline) ? at.parentElement : null;
    at = at?.nextSibling ?? null;
    while (at instanceof Element && at.matches(inline) && at.firstChild) at = at.firstChild;
    if (at instanceof Element && !at.matches(inline)) return at.matches("img");
    if (at instanceof Text) seen += at.data;
    if (/[^-._]/.test(seen)) break;
  }
  return more.test(seen);
}

function mark(node: Text, people: Map<string, SharedWith>, show: (person: SharedWith) => void) {
  const text = node.data;
  if (!text.includes("@") || node.parentElement?.closest("a,code,pre,button,kbd,samp")) return;
  const parts: (string | HTMLElement)[] = [];
  let at = 0;
  for (const match of text.matchAll(word)) {
    const handle = match[1];
    if (!handle) continue;
    const person = people.get(handle);
    if (!person) continue;
    const start = match.index + match[0].indexOf("@");
    if (start + handle.length + 1 === text.length && goesOn(node)) continue;
    const button = document.createElement("button");
    button.type = "button";
    button.className = person.state === "invited" ? "cz-mention waiting" : "cz-mention";
    button.textContent = `@${handle}`;
    button.onclick = () => show(person);
    parts.push(text.slice(at, start), button);
    at = start + handle.length + 1;
  }
  if (parts.length) node.replaceWith(...parts, text.slice(at));
}

export function lightNames(root: HTMLElement, people: Map<string, SharedWith>, show: (person: SharedWith) => void) {
  const draw = () => {
    observer.disconnect();
    for (const el of root.querySelectorAll(prose)) {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      const nodes: Text[] = [];
      for (let n = walker.nextNode(); n; n = walker.nextNode()) nodes.push(n as Text);
      for (const n of nodes) mark(n, people, show);
    }
    // The viewer draws some pages after the first render, and swaps them on version changes.
    observer.observe(root, { childList: true, subtree: true });
  };
  const observer = new MutationObserver((records) => {
    // Typing an answer and opening a dialog also change the column, not the prose.
    if (
      records.some((record) =>
        Array.from(record.addedNodes).some(
          (node) => node.parentElement?.closest(prose) || (node instanceof Element && (node.matches(prose) || node.querySelector(prose))),
        ),
      )
    )
      draw();
  });
  draw();
  return () => {
    observer.disconnect();
    for (const button of root.querySelectorAll("button.cz-mention")) button.replaceWith(button.textContent ?? "");
  };
}
