import { useCallback } from "react";
import { SourceScope, useShell } from "../../app/shell";
import { SwipeBack } from "../../ui/EdgeSwipe";
import { CanvasScreen } from "./CanvasScreen";

/** The canvas editor in its source; another source or draft is another editor. */
export function CanvasPage(props: { source: string; artifactId?: string; draftId?: string }) {
  const { source, artifactId, draftId } = props;
  const { nav } = useShell();
  const back = useCallback(() => nav({ type: "pop" }), [nav]);
  return (
    <SwipeBack onSwipe={back}>
      <SourceScope sourceId={source}>
        <CanvasScreen key={`${source}/${artifactId ?? draftId ?? "new"}`} artifactId={artifactId} draftId={draftId} />
      </SourceScope>
    </SwipeBack>
  );
}
