// The page got another version while a part was being changed: the ways on that a drawing has too (DrawingChoices.tsx).
import { drawingConflict } from "@cadenza/app-state/web";
import { agentLabel, versionOnScreen } from "@cadenza/app-state";
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { foundPath } from "../../app/router.tsx";

export function Newer({
  id,
  view,
  keep,
  use,
}: {
  id: string;
  view: ThreadView;
  keep: (newest: PostView) => void;
  use: () => Promise<void>;
}) {
  const newest = view.posts.at(-1);
  if (!newest) return null;
  const n = versionOnScreen(view.posts);
  const writer = newest.author?.name || (newest.made_by?.agent ? agentLabel(newest.made_by.agent) : undefined);
  const other = `version ${n}`;
  return (
    <div role="alert" className="newer">
      <p>{drawingConflict(n, writer, "writing")}</p>
      <button type="button" className="btn pri" onClick={() => keep(newest)}>
        {S.drawing.keep} {n + 1}
      </button>
      <button type="button" className="btn" onClick={() => void use()}>
        Use {other}
      </button>
      <button type="button" className="btn" onClick={() => window.open(foundPath(id, newest.id), "_blank", "noopener")}>
        Look at {other}
      </button>
    </div>
  );
}
