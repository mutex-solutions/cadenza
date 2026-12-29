// An agent supplied the source alone. Display the picture even if somebody else already kept one.
import type { FileRef } from "@cadenza/app-transport/api";
import type { Services } from "../../../app/services.tsx";
import { storesPicture } from "../../../app/drawnPictures.ts";
import { loadDrawing } from "./loadDrawing.ts";
import { S } from "@cadenza/strings";
import { DrawingError, readScene, type Resolve } from "./scene.ts";
async function draw(file: FileRef, resolve: Resolve) {
  const scene = await readScene(file, resolve);
  const { pictures } = await loadDrawing();
  return pictures(scene).catch(() => {
    throw new DrawingError(S.drawing.damaged);
  });
}

export async function preview(app: Services, file: FileRef, resolve: Resolve, dark: boolean, keep?: { id: string; version: number }) {
  const drawn = draw(file, resolve);
  if (keep)
    storesPicture(
      drawn
        .then((image) => image.upload(app.upload))
        .then((views) => app.client.call("drawing-pictures", { params: { id: keep.id }, body: { version: keep.version, ...views } })),
    );
  const image = await drawn;
  return dark ? image.dark : image.light;
}
