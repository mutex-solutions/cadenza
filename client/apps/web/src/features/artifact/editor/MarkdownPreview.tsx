import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { markdownBlocks, pictureSpace } from "@cadenza/app-state";
import { prepareMarkdownTables } from "@cadenza/viewer";
import { MdSpans as Spans } from "./MdSpans.tsx";

type Resolve = (sha: string, name: string) => Promise<string>;

/** A file only just attached has no link before the draft holding it is saved, so a refused one is asked for again then. */
function PreviewFile({ file, alt, resolve, saved }: { file: FileRef; alt: string; resolve: Resolve; saved: boolean }) {
  const [url, setUrl] = useState("");
  const [refused, setRefused] = useState(false);
  const [came, setCame] = useState(false);
  useEffect(() => {
    if (url || (refused && !saved)) return;
    let active = true;
    void resolve(file.sha256, file.name).then(
      (u) => {
        if (active) setUrl(u);
      },
      () => {
        if (active) setRefused(true);
      },
    );
    return () => {
      active = false;
    };
  }, [file.sha256, file.name, resolve, saved, refused, url]);
  const picture = file.type.startsWith("image/");
  // One of a known size keeps its place while its link is asked for.
  if (!url && !(picture && file.width && file.height)) return <span>{file.name}</span>;
  return picture ? (
    <img
      className="cz-inline-img"
      src={url || undefined}
      alt={alt || file.name}
      onLoad={() => setCame(true)}
      {...(came ? {} : pictureSpace(file))}
    />
  ) : (
    <a download={file.name} href={url}>
      {file.name}
    </a>
  );
}

/** The Preview tab: the draft's Markdown as blocks, headings and tables as the published artifact shows them (no HTML, so nothing typed runs). */
export function MarkdownPreview({
  body,
  files,
  resolveFile,
  saved = true,
}: {
  body: string;
  files?: FileRef[];
  resolveFile?: Resolve;
  saved?: boolean;
}) {
  const preview = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (preview.current) return prepareMarkdownTables(preview.current);
  }, [body]);
  const blocks = markdownBlocks(body, files);
  if (!blocks.length) return <p className="cz-muted">Nothing to preview yet.</p>;
  return (
    <div className="cz-md" ref={preview}>
      {blocks.map((b, i) => {
        switch (b.kind) {
          case "file":
            return resolveFile ? (
              <PreviewFile key={`${i}:${b.file.sha256}:${b.file.name}`} file={b.file} alt={b.alt} resolve={resolveFile} saved={saved} />
            ) : (
              <span key={i}>{b.file.name}</span>
            );
          case "heading": {
            const H = `h${b.level}` as "h1" | "h2" | "h3";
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
                    {b.done?.[k] !== undefined && (
                      <input type="checkbox" disabled checked={b.done[k]} aria-label={b.done[k] ? "Done" : "To do"} />
                    )}
                    <Spans spans={item} />
                  </li>
                ))}
              </L>
            );
          }
          case "table":
            return (
              <div key={i} className="cz-md-scroll">
                <table>
                  <thead>
                    <tr>
                      {b.head.map((cell, k) => (
                        <th key={k}>
                          <Spans spans={cell} />
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {b.rows.map((row, r) => (
                      <tr key={r}>
                        {row.map((cell, k) => (
                          <td key={k}>
                            <Spans spans={cell} />
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            );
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
