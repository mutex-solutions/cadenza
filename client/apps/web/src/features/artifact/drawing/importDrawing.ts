// Keep the upload dialog's audience and retry id, but prepare an editable version.
import { embeddedPage } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import type { Services } from "../../../app/services.tsx";
import { loadDrawing } from "./loadDrawing.ts";
import { readScene, storeScene } from "./scene.ts";
export async function importDrawing(file: File, send: Services["upload"]) {
  const scene = await readScene(file, async () => "").catch((error: unknown) => {
    if (error instanceof Error && error.message === embeddedPage(file.name)) throw error;
    throw Error(S.drawing.invalid);
  });
  const image = await (await loadDrawing()).pictures(scene);
  return { ...(await image.upload(send)), ...(await storeScene(scene, send)) };
}
