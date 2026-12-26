/** The trace of one of your artifacts: who did what, and when, newest first, under their days. It loads when opened. */
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { traceDays, traceWords, wrapLine } from "@cadenza/app-state";
import type { ArtifactSharing, PostView, TraceLine } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Dialog, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import "./trace.css";

interface Read {
  sharing: ArtifactSharing;
  lines: TraceLine[];
  /** The before of the next page; none on the last one. */
  next?: number;
}

const time = (ms: number) => new Date(ms).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

export function TraceDialog({ id, title, posts, onClose }: { id: string; title: string; posts: PostView[]; onClose: () => void }) {
  const { client } = useServices();
  const [read, setRead] = useState<Read | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    // Who you are and which page or copy a line is about come with who can see it.
    Promise.all([client.call("trace", { params: { id } }), client.call("sharing", { params: { id } })]).then(
      ([{ lines, next }, sharing]) => setRead({ sharing, lines, next }),
      setError,
    );
  }, [client, id]);
  useEffect(load, [load]);

  const list = useRef<HTMLDivElement>(null);
  const [firstNew, setFirstNew] = useState<number>();
  const earlier = useAction(async (before: number) => {
    const { lines, next } = await client.call("trace", { params: { id }, query: { before } });
    setRead((r) => r && { ...r, lines: [...r.lines, ...lines], next });
    setFirstNew(lines[0]?.seq);
  });
  // The button goes with the last page, and reading goes on where it was pressed.
  useLayoutEffect(() => {
    if (firstNew) list.current?.querySelector<HTMLElement>(`[data-seq="${firstNew}"]`)?.focus();
  }, [firstNew]);

  const next = read?.next;
  const words = useMemo(() => read && traceWords({ sharing: read.sharing, posts, lines: read.lines }), [read, posts]);
  return (
    <Dialog title={S.artifact.trace} label={`Trace of “${title}”`} onClose={onClose}>
      <p className="dlg-hint" dir="auto">
        {title}
      </p>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && !read && (
        <p className="dlg-hint" role="status">
          Loading…
        </p>
      )}
      {read && words && (
        <>
          <div ref={list} className="trace">
            {traceDays(read.lines).map((day) => (
              <section key={day.label}>
                <h3>{day.label}</h3>
                <ul aria-label={day.label}>
                  {day.lines.map((l) => {
                    const { who, of, what } = words(l);
                    return (
                      <li key={l.seq} data-seq={l.seq} tabIndex={-1}>
                        <time dateTime={new Date(l.at).toISOString()}>{time(l.at)}</time>
                        <span>
                          <b>{who}</b>
                          {of && `, ${of},`} {wrapLine(what)}
                        </span>
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))}
            {!read.lines.length && <p className="dlg-hint">{S.artifact.emptyTrace}</p>}
          </div>
          <ErrorText error={earlier.error} />
          {next && (
            <button type="button" className="btn" disabled={earlier.busy} onClick={() => void earlier.run(next)}>
              Show earlier
            </button>
          )}
          <p className="dlg-hint">{S.artifact.traceNote}</p>
        </>
      )}
    </Dialog>
  );
}
