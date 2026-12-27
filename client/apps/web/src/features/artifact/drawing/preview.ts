// An agent supplied the source alone. Display the picture even if somebody else already kept one.
import type { FileRef } from "@cadenza/app-transport/api";
import type { Services } from "../../../app/services.tsx";
import { loadDrawing } from "./loadDrawing.ts";
import { S } from "@cadenza/strings";
import { DrawingError, readScene, type Resolve } from "./scene.ts";
export async function preview(app: Services, file: FileRef, resolve: Resolve, dark: boolean, keep?: { id: string; version: number }) {
  const scene = await readScene(file, resolve);
  const { pictures } = await loadDrawing();
  const image = await pictures(scene).catch(() => {
    throw new DrawingError(S.drawing.damaged);
  });
  if (keep)
    void image
      .upload(app.upload)
      .then((views) => app.client.call("drawing-pictures", { params: { id: keep.id }, body: { version: keep.version, ...views } }))
      .catch(() => undefined);
  return dark ? image.dark : image.light;
}
