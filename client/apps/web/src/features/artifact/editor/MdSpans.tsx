import type { Span } from "@cadenza/app-state";

/** Inline runs of a previewed Markdown block: plain, bold, italic, code. */
export function MdSpans({ spans }: { spans: Span[] }) {
  return (
    <>
      {spans.map((s, i) => {
        if (s.code) return <code key={i}>{s.text}</code>;
        if (s.bold) return <strong key={i}>{s.text}</strong>;
        if (s.italic) return <em key={i}>{s.text}</em>;
        return <span key={i}>{s.text}</span>;
      })}
    </>
  );
}
