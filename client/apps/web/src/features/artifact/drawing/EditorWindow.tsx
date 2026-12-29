// Keep the editor reachable (and dismissible) even before its code has arrived.
import { useLayoutEffect, useRef, useSyncExternalStore, type ComponentProps } from "react";
import { createPortal } from "react-dom";
import { Icon, trapTab } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import { lazy, LoadingBoundary } from "../../../app/lazy.ts";
import { getTrouble, onTrouble } from "../../../app/staleChunks.ts";
import { ToolsStatus } from "./ToolsStatus.tsx";
import "../ui/ui.css";
import "./drawing.css";

const Editor = lazy(() => import("./DrawingEditor.tsx"));

/** The app's own message lies under the editor, out of reach. */
function NeedsReload() {
  if (useSyncExternalStore(onTrouble, getTrouble) !== "reload") return null;
  return (
    <div role="alert">
      <span>{S.drawing.reload}</span>
      <button className="cz-btn" onClick={() => location.reload()}>
        {S.app.reload}
      </button>
    </div>
  );
}

export function EditorWindow(props: ComponentProps<typeof Editor>) {
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const dialog = box.current;
    if (!dialog) return;
    const before = document.activeElement as HTMLElement | null;
    const root = document.getElementById("root");
    const inert = root?.inert ?? false;
    if (root) root.inert = true;
    const tab = (event: KeyboardEvent) => trapTab(event, dialog);
    dialog.addEventListener("keydown", tab);
    dialog.focus();
    return () => {
      dialog.removeEventListener("keydown", tab);
      if (root) root.inert = inert;
      before?.focus();
    };
  }, []);
  const waiting = (
    <>
      <div className="draw-bar">
        <button className="cz-link draw-back" aria-label="Back" onClick={() => props.close()}>
          <Icon name="back" size={24} />
        </button>
        <strong>{props.start.title || S.drawing.untitled}</strong>
      </div>
      <ToolsStatus />
    </>
  );
  return createPortal(
    <div className="draw-page" role="dialog" aria-modal="true" aria-label={S.drawing.name} ref={box} tabIndex={-1}>
      <NeedsReload />
      <LoadingBoundary fallback={waiting}>
        <Editor {...props} />
      </LoadingBoundary>
    </div>,
    document.body,
  );
}
