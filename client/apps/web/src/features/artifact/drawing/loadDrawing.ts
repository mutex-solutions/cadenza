// Do this before the first import: font URLs are made as the module starts.
import { untilLoaded } from "../../../app/staleChunks.ts";
export function loadDrawing(left?: AbortSignal) {
  Object.assign(window, { EXCALIDRAW_ASSET_PATH: location.origin + "/drawing-fonts/" });
  return untilLoaded(() => import("./engine.tsx"), undefined, left);
}
