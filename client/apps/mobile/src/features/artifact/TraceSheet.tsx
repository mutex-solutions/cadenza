/** The owner's trace, newest first. Keep the names and action words the same as on the web. */
import { useEffect, useState } from "react";
import { S } from "@cadenza/strings";
import { traceDays, traceWords } from "@cadenza/app-state";
import type { ArtifactSharing, PostView, Trace } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Sheet } from "../../ui/Sheet";

export function TraceSheet({ id, posts, onClose }: { id: string; posts: PostView[]; onClose: () => void }) {
  const { client } = useApp();
  const [read, setRead] = useState<Trace & { sharing: ArtifactSharing }>();
  const [error, setError] = useState("");
  const [page, request] = useState<{ before?: number }>({});
  useEffect(() => {
    let live = true;
    setError("");
    const params = { id };
    const load = async () => {
      const [trace, sharing] = await Promise.all([
        client.call("trace", { params, query: page }),
        page.before ? undefined : client.call("sharing", { params }),
      ]);
      if (!live) return;
      if (sharing) setRead({ ...trace, sharing });
      else setRead((old) => old && { ...old, next: trace.next, lines: old.lines.concat(trace.lines) });
    };
    void load().catch((e) => {
      if (live) setError(errorText(e));
    });
    return () => {
      live = false;
    };
  }, [client, id, page]);
  const say = read && traceWords({ ...read, posts });
  return (
    <Sheet visible title={S.artifact.trace} onClose={onClose}>
      {read && say && read.lines.length ? (
        <CellGroup>
          {traceDays(read.lines).map((day) =>
            day.lines.map((line) => {
              const { who, of, what } = say(line);
              const time = new Date(line.at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
              return <Cell key={line.seq} title={`${who}${of ? `, ${of},` : ""} ${what}`} sub={`${day.label} · ${time}`} />;
            }),
          )}
        </CellGroup>
      ) : null}
      {error ? (
        <>
          <Cell title={error} tone="danger" />
          <LinkButton label="Try again" onPress={() => request({ ...page })} />
        </>
      ) : !read || (page.before && page.before === read.next) ? (
        <Cell title="Loading…" />
      ) : read.next ? (
        <LinkButton label={S.artifact.earlier} onPress={() => request({ before: read.next })} />
      ) : !read.lines.length ? (
        <Cell title={S.artifact.emptyTrace} />
      ) : null}
    </Sheet>
  );
}
