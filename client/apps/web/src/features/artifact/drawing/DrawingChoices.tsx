// A local draft or another writer's save needs a decision before saving again.
import { useContext } from "react";
import { drawingConflict, drawingTime } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { PathBase, foundPath } from "../../../app/router.tsx";
import { editorId } from "../note/noteStart.ts";
import type { Session } from "./session.ts";

const text = S.drawing;
export function DrawingChoices({ session: s, owner, discard }: { session: Session; owner?: string; discard: () => void }) {
  const base = useContext(PathBase);
  const { draft: d, conflict: c } = s;
  const writer = c?.name || owner;
  const other = `version ${c?.version}`;
  const changed = d.changed && new Date(d.changed);
  return (
    <>
      {s.resume && (
        <div role="alert">
          <span>
            {text.resume}{" "}
            {changed && (
              <time dateTime={changed.toISOString()}>
                {drawingTime(changed.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }))}
              </time>
            )}
          </span>
          <button className="cz-btn primary" onClick={() => void s.save(true)}>
            {text.saveThem}
          </button>
          <button className="cz-btn" onClick={discard}>
            {text.discard}
          </button>
        </div>
      )}
      {c && (
        <div role="alert" className="draw-conflict">
          <span>{drawingConflict(c.version, writer)}</span>
          <button
            className="cz-btn primary"
            onClick={() => {
              s.draft = { ...d, version: c.version, retry: editorId() };
              s.conflict = undefined;
              void s.save(true);
            }}
          >
            {text.keep} {c.version + 1}
          </button>
          <button className="cz-btn" onClick={() => void s.mayUse().then((yes) => yes && discard())}>
            Use {other}
          </button>
          <button className="cz-btn" onClick={() => d.id && window.open(base + foundPath(d.id, c.post), "_blank", "noopener")}>
            Look at {other}
          </button>
        </div>
      )}
    </>
  );
}
