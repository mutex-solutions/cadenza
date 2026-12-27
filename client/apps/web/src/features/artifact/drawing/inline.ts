// An inline drawing pairs one editable source with an ordinary picture for other readers.
import { S } from "@cadenza/strings";
import { loadDrawing } from "./loadDrawing.ts";
import type { Services } from "../../../app/services.tsx";
import type { Sent } from "./unsavedDrawings.ts";
import type { FileRef } from "@cadenza/app-transport/api";
import { drawingPicture } from "@cadenza/app-state";
import { data, DrawingError, readScene, sceneFile, type Resolve, type Scene } from "./scene.ts";

// A source supplied without its companion picture still opens in the writing page.
export async function renderInline(file: FileRef, resolve: Resolve) {
  const scene = await readScene(file, resolve);
  const picture = await (await loadDrawing()).pictures(scene);
  return data(await picture.png());
}

async function storeSource(scene: Scene, source: File, upload: Services["upload"]) {
  if (scene.elements.some((e) => e.type === "image")) throw Error(S.drawing.inlinePhoto);
  const [file] = await upload([source]);
  if (!file) throw Error();
  return file;
}

async function storePreview(scene: Scene, file: FileRef, upload: Services["upload"]) {
  const picture = await (await loadDrawing()).pictures(scene);
  const png = await picture.png();
  // Tie the preview to these exact scene bytes.
  const [preview] = await upload([new File([png], `drawing-${file.sha256}.png`, { type: "image/png" })]);
  if (!preview) throw Error();
  return { preview, png };
}

/** A picture that takes its room the moment it is put on the page: the browser has read it already. */
async function readyPicture(png: Blob): Promise<HTMLImageElement> {
  const image = new Image();
  image.src = await data(png);
  // One that can't be read shows its line, as any other.
  await image.decode().catch(() => undefined);
  return image;
}

/** shown: the drawing as this browser has it, for before the server gives it. */
export async function importInline(source: File, upload: Services["upload"]) {
  if (source.size > 2 * 1024 * 1024) throw Error("Choose a drawing up to 2 MB.");
  const scene = await readScene(source, async () => "").catch((e: unknown) => {
    throw e instanceof DrawingError ? e : Error(S.drawing.failed);
  });
  if (Object.keys(scene.files).length) throw Error(S.drawing.inlinePhoto);
  // Not the file itself: a shape the board can't read is repaired in the scene only.
  const file = await storeSource(scene, sceneFile(scene, source.name), upload);
  const { preview, png } = await storePreview(scene, file, upload);
  return { file, preview, shown: await readyPicture(png) };
}

// Replace one named attachment, checking the newer note again after a conflict. Newer words stay: only a drawing that
// is another one by now needs a decision. sending: just before the note is saved.
export async function saveInline({ client, upload }: Services, d: Sent, name: string, sending: () => void) {
  if (!d.id) throw Error();
  const params = { id: d.id };
  const note = await client.call("note-text", { params });
  const index = note.files.findIndex((f) => f.name === name);
  const old = note.files[index];
  if (!old) throw Error("This note no longer has the drawing.");
  const file = await storeSource(d.scene, sceneFile({ ...d.scene, files: {} }, name), upload);
  // An earlier save arrived, and only its answer didn't.
  if (file.sha256 === old.sha256) return { artifact_id: d.id, version: note.version, from: file.sha256 };
  const { preview } = await storePreview(d.scene, file, upload);
  const files = note.files.slice();
  files[index] = { ...file, name };
  const previous = drawingPicture(files, old);
  if (previous) files[files.indexOf(previous)] = preview;
  else files.push(preview);
  const body = note.body.replaceAll(`cadenza-file:${old.sha256}`, `cadenza-file:${file.sha256}`);
  sending();
  const base_version = old.sha256 === d.from ? note.version : d.version;
  const saved = await client.call("note-save", { params, body: { body, files, base_version, save_id: d.retry } });
  return { ...saved, from: file.sha256 };
}
