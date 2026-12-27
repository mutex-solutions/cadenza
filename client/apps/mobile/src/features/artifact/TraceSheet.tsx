/** The owner's trace, newest first. Keep the names and action words the same as on the web. */
import { Fragment, useEffect, useState } from "react";
import { S } from "@cadenza/strings";
import { traceDays, traceWords, wrapLine } from "@cadenza/app-state";
import type { ArtifactSharing, PostView, Trace } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { MONO } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";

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
      {read &&
        say &&
        traceDays(read.lines).map((day) => (
          <Fragment key={day.label}>
            <SectionLabel inSheet>{day.label}</SectionLabel>
            <CellGroup>
              {day.lines.map((line) => {
                const { who, of, what } = say(line);
                const time = new Date(line.at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
                return (
                  <Cell
                    key={line.seq}
                    title={
                      <>
                        <Text style={{ fontFamily: MONO, fontWeight: "700" }}>{who}</Text>
                        {of ? `, ${of},` : ""} {wrapLine(what)}
                      </>
                    }
                    sub={time}
                  />
                );
              })}
            </CellGroup>
          </Fragment>
        ))}
      {error ? (
        <>
          <Cell title={error} tone="danger" />
          <LinkButton inset label="Try again" onPress={() => request({ ...page })} />
        </>
      ) : !read || (page.before && page.before === read.next) ? (
        <Cell title="Loading…" />
      ) : read.next ? (
        <LinkButton inset label={S.artifact.earlier} onPress={() => request({ before: read.next })} />
      ) : !read.lines.length ? (
        <Cell title={S.artifact.emptyTrace} />
      ) : null}
      {read && <Note>{S.artifact.traceNote}</Note>}
    </Sheet>
  );
}
