// An inline drawing pairs one editable source with an ordinary picture for other readers.
import { S } from "@cadenza/strings";
import { loadDrawing } from "./loadDrawing.ts";
import type { Services } from "../../../app/services.tsx";
import type { Draft } from "./unsavedDrawings.ts";
import type { FileRef } from "@cadenza/app-transport/api";
import { drawingPicture } from "@cadenza/app-state";
import { data, portable, readScene, type Resolve, type Scene } from "./scene.ts";

// A source supplied without its companion picture still opens in the writing page.
export async function renderInline(file: FileRef, resolve: Resolve) {
  const scene = await readScene(file, resolve);
  const picture = await (await loadDrawing()).pictures(scene);
  return data(await picture.png());
}

async function storeInline(scene: Scene, source: File, upload: Services["upload"]) {
  if (scene.elements.some((e) => e.type === "image")) throw Error(S.drawing.inlinePhoto);
  const [file] = await upload([source]);
  if (!file) throw Error();
  // Tie the preview to these exact scene bytes.
  const picture = await (await loadDrawing()).pictures(scene);
  const [preview] = await upload([new File([await picture.png()], `drawing-${file.sha256}.png`, { type: "image/png" })]);
  if (!preview) throw Error();
  return { file, preview };
}

export async function importInline(source: File, upload: Services["upload"]) {
  if (source.size > 2 * 1024 * 1024) throw Error("Choose a drawing up to 2 MB.");
  const scene = await readScene(source, async () => "").catch(() => {
    throw Error(S.drawing.failed);
  });
  if (Object.keys(scene.files).length) throw Error(S.drawing.inlinePhoto);
  return storeInline(scene, source, upload);
}

// Replace one named attachment, checking the newer note again after a conflict.
export async function saveInline({ client, upload }: Services, d: Draft, name: string) {
  if (!d.id) throw Error();
  const params = { id: d.id };
  const note = await client.call("note-text", { params });
  const index = note.files.findIndex((f) => f.name === name);
  const old = note.files[index];
  if (!old) throw Error("This note no longer has the drawing.");
  const source = new File([portable({ ...d.scene, files: {} })], name);
  const { file, preview } = await storeInline(d.scene, source, upload);
  const files = note.files.slice();
  files[index] = { ...file, name };
  const previous = drawingPicture(files, old);
  if (previous) files[files.indexOf(previous)] = preview;
  else files.push(preview);
  const body = note.body.replaceAll(`cadenza-file:${old.sha256}`, `cadenza-file:${file.sha256}`);
  return client.call("note-save", { params, body: { body, files, base_version: d.version, save_id: d.retry } });
}
