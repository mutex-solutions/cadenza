import { useLayoutEffect, useMemo, useRef } from "react";
import { prepareMarkdownTables } from "@cadenza/viewer";
import { markdownTemplate } from "@cadenza/viewer/markdown";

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

/** @internal Exported for its tests. */
export function safeHtml(html: string): string {
  return markdownTemplate(document, html).innerHTML;
}
