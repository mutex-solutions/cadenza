import { markdownBlocks } from "@cadenza/app-state";
import { MdSpans as Spans } from "./MdSpans.tsx";

/** The Preview tab: the draft's Markdown as text blocks (no HTML, so nothing typed runs). */
export function MarkdownPreview({ body }: { body: string }) {
  const blocks = markdownBlocks(body);
  if (!blocks.length) return <p className="cz-muted">Nothing to preview yet.</p>;
  return (
    <div className="cz-md">
      {blocks.map((b, i) => {
        switch (b.kind) {
          case "heading": {
            const H = `h${b.level + 1}` as "h2" | "h3" | "h4";
            return (
              <H key={i}>
                <Spans spans={b.spans} />
              </H>
            );
          }
          case "list": {
            const L = b.ordered ? "ol" : "ul";
            return (
              <L key={i}>
                {b.items.map((item, k) => (
                  <li key={k}>
                    <Spans spans={item} />
                  </li>
                ))}
              </L>
            );
          }
          case "quote":
            return (
              <blockquote key={i}>
                <Spans spans={b.spans} />
              </blockquote>
            );
          case "code":
            return <pre key={i}>{b.text}</pre>;
          case "paragraph":
            return (
              <p key={i}>
                <Spans spans={b.spans} />
              </p>
            );
        }
      })}
    </div>
  );
}
