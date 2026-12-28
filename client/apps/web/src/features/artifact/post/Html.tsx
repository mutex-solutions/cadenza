import { useLayoutEffect, useMemo, useRef } from "react";
import { prepareMarkdownTables } from "@cadenza/viewer";

/**
 * Markdown a server rendered (summary_html, text_html). Other servers' posts show here too, so it is never
 * trusted: only Markdown's tags and attributes are kept, and links and images only with safe addresses.
 */
export function Html({ html, className, id, tableName }: { html: string; className?: string; id?: string; tableName?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const markup = useMemo(() => ({ __html: safeHtml(html) }), [html]);
  useLayoutEffect(() => {
    const el = ref.current;
    if (el?.querySelector("table")) return prepareMarkdownTables(el, tableName);
  }, [markup, tableName]);
  return <div ref={ref} id={id} className={className} dangerouslySetInnerHTML={markup} />;
}

const TAGS = new Set(
  "p br hr h1 h2 h3 h4 h5 h6 em strong del s code pre blockquote ul ol li a img table thead tbody tr th td input span div sup sub".split(
    " ",
  ),
);
/** Elements dropped with everything in them; any other unknown element keeps only its text. */
const DROP = new Set(
  "script style iframe frame frameset object embed template noscript svg math form textarea select button link meta base title head".split(
    " ",
  ),
);
const ATTRS: Record<string, string[]> = {
  a: ["href", "title"],
  img: ["src", "alt", "title"],
  ol: ["start"],
  th: ["align"],
  td: ["align"],
  input: ["type", "checked", "disabled"],
  code: ["class"],
};

/** An address with no scheme (a relative link, a file's name) or one of these. */
function safeUrl(url: string, img: boolean): boolean {
  const u = url.trim();
  // The browser drops some control characters before it reads an address: with one, the scheme here isn't the one it finds.
  if (/\p{Cc}/u.test(u)) return false;
  const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(u)?.[1]?.toLowerCase();
  if (!scheme) return !/^[\\/]{2}/.test(u);
  if (scheme === "https" || scheme === "http") return true;
  return img ? scheme === "cadenza-file" || scheme === "blob" || /^data:image\/(png|gif|jpe?g|webp);/i.test(u) : scheme === "mailto";
}

function clean(el: Element): void {
  for (const child of [...el.children]) {
    const tag = child.tagName.toLowerCase();
    if (DROP.has(tag)) {
      child.remove();
      continue;
    }
    clean(child);
    if (!TAGS.has(tag)) {
      child.replaceWith(...child.childNodes);
      continue;
    }
    // The server writes a column's alignment as a style, which is never kept.
    const align = tag === "th" || tag === "td" ? /^text-align:\s*(left|center|right);?$/.exec(child.getAttribute("style") ?? "") : null;
    if (align?.[1]) child.setAttribute("align", align[1]);
    const keep = ATTRS[tag] ?? [];
    for (const a of [...child.attributes]) {
      const ok =
        keep.includes(a.name) &&
        ((a.name !== "href" && a.name !== "src") || safeUrl(a.value, tag === "img")) &&
        // A code block's language only, never one of this app's own classes.
        (a.name !== "class" || /^language-[\w-]+$/.test(a.value));
      if (!ok) child.removeAttribute(a.name);
    }
    // Keep attachment references inert until the signed URL is ready.
    const src = tag === "img" && child.getAttribute("src");
    if (src && src.startsWith("cadenza-file:")) {
      child.removeAttribute("src");
      child.setAttribute("data-file", src);
      // It is drawn as a block: the end of its own line would add an empty one.
      if (child.nextSibling?.nodeName === "BR") child.nextSibling.remove();
    }
    if (tag === "input") {
      if (child.getAttribute("type") !== "checkbox") child.remove();
      else {
        child.setAttribute("lang", "en");
        child.setAttribute("aria-label", child.hasAttribute("checked") ? "Done" : "To do");
      }
    }
    if (tag === "a") {
      child.setAttribute("target", "_blank");
      child.setAttribute("rel", "noopener noreferrer");
    }
  }
}

/** @internal Exported for its tests. */
export function safeHtml(html: string): string {
  const t = document.createElement("template");
  t.innerHTML = html;
  clean(t.content as unknown as Element);
  return t.innerHTML;
}
