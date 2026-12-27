import { Fragment } from "react";
import type { Span } from "@cadenza/app-state";

const lines = (text: string) =>
  text.split("\n").map((line, i) => (
    <Fragment key={i}>
      {i > 0 && <br />}
      {line}
    </Fragment>
  ));

/** Inline runs of a previewed Markdown block: plain, bold, italic, code, links (opened in a new tab). */
export function MdSpans({ spans }: { spans: Span[] }) {
  return (
    <>
      {spans.map((s, i) => {
        if (s.href)
          return (
            <a key={i} href={s.href} target="_blank" rel="noopener noreferrer">
              {lines(s.text)}
            </a>
          );
        if (s.code) return <code key={i}>{lines(s.text)}</code>;
        if (s.bold) return <strong key={i}>{lines(s.text)}</strong>;
        if (s.italic) return <em key={i}>{lines(s.text)}</em>;
        return <span key={i}>{lines(s.text)}</span>;
      })}
    </>
  );
}
