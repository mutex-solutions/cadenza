// Leave editing a selection and moving it with the arrows to the drawing package.
import { CaptureUpdateAction, convertToExcalidrawElements, viewportCoordsToSceneCoords } from "@excalidraw/excalidraw";
import type { ExcalidrawImperativeAPI } from "@excalidraw/excalidraw/types";
import type { KeyboardEvent } from "react";

export function placeShape(event: KeyboardEvent, api: ExcalidrawImperativeAPI | null) {
  if (!api || event.key !== "Enter" || event.repeat || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  if (!(event.target instanceof HTMLElement && event.target.matches(".excalidraw-container"))) return;
  const state = api.getAppState();
  const { type } = state.activeTool;
  if (state.newElement || state.openDialog || state.openMenu || state.viewModeEnabled) return;
  if (type !== "rectangle" && type !== "diamond" && type !== "ellipse") return;
  const center = viewportCoordsToSceneCoords(
    { clientX: state.offsetLeft + state.width / 2, clientY: state.offsetTop + state.height / 2 },
    state,
  );
  const [shape] = convertToExcalidrawElements([
    {
      type,
      x: center.x - 60,
      y: center.y - 40,
      width: 120,
      height: 80,
      strokeColor: state.currentItemStrokeColor,
      backgroundColor: state.currentItemBackgroundColor,
      fillStyle: state.currentItemFillStyle,
      strokeWidth: state.currentItemStrokeWidth,
      strokeStyle: state.currentItemStrokeStyle,
      roughness: state.currentItemRoughness,
      opacity: state.currentItemOpacity,
    },
  ]);
  if (!shape) return;
  event.preventDefault();
  event.stopPropagation();
  api.setActiveTool({ type: "selection" });
  api.updateScene({
    elements: [...api.getSceneElementsIncludingDeleted(), shape],
    appState: { selectedElementIds: { [shape.id]: true } },
    captureUpdate: CaptureUpdateAction.IMMEDIATELY,
  });
}
