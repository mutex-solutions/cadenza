import { useEffect, useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { markdownBlocks } from "@cadenza/app-state";
import { MdSpans as Spans } from "./MdSpans.tsx";

type Resolve = (sha: string) => Promise<string>;

function PreviewFile({ file, alt, resolve }: { file: FileRef; alt: string; resolve: Resolve }) {
  const [url, setUrl] = useState("");
  useEffect(() => {
    let active = true;
    void resolve(file.sha256).then(
      (u) => {
        if (active) setUrl(u);
      },
      () => {},
    );
    return () => {
      active = false;
    };
  }, [file.sha256, resolve]);
  if (!url) return <span>{file.name}</span>;
  return file.type.startsWith("image/") ? (
    <img className="cz-inline-img" src={url} alt={alt} />
  ) : (
    <a download={file.name} href={url}>
      {file.name}
    </a>
  );
}

/** The Preview tab: the draft's Markdown as text blocks (no HTML, so nothing typed runs). */
export function MarkdownPreview({ body, files, resolveFile }: { body: string; files?: FileRef[]; resolveFile?: Resolve }) {
  const blocks = markdownBlocks(body, files);
  if (!blocks.length) return <p className="cz-muted">Nothing to preview yet.</p>;
  return (
    <div className="cz-md">
      {blocks.map((b, i) => {
        switch (b.kind) {
          case "file":
            return resolveFile ? (
              <PreviewFile key={`${i}:${b.file.sha256}`} file={b.file} alt={b.alt} resolve={resolveFile} />
            ) : (
              <span key={i}>{b.file.name}</span>
            );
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
