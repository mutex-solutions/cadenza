// Keep the upload dialog's audience and retry id, but prepare an editable version.
import { S } from "@cadenza/strings";
import type { Services } from "../../../app/services.tsx";
import { loadDrawing } from "./loadDrawing.ts";
import { DrawingError, readScene, storeScene } from "./scene.ts";
export async function importDrawing(file: File, send: Services["upload"]) {
  const scene = await readScene(file, async () => "").catch((error: unknown) => {
    if (error instanceof DrawingError) throw error;
    throw Error(S.drawing.invalid);
  });
  const stored = await storeScene(scene, send);
  const image = await (await loadDrawing()).pictures(scene);
  return { ...stored, ...(await image.upload(send)) };
}
