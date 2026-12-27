// Keep the upload dialog's audience and retry id, but prepare an editable version.
import type { Services } from "../../../app/services.tsx";
import { loadDrawing } from "./loadDrawing.ts";
import { readScene, storeScene } from "./scene.ts";
export async function importDrawing(file: File, send: Services["upload"]) {
  const scene = await readScene(file, async () => "");
  const image = await (await loadDrawing()).pictures(scene);
  return { ...(await image.upload(send)), ...(await storeScene(scene, send)) };
}
