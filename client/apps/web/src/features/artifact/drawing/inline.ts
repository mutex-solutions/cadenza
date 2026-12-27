// Replace one named attachment, never a note's words. A newer note is checked again after a conflict.
import { S } from "@cadenza/strings";
import { loadDrawing } from "./loadDrawing.ts";
import type { Services } from "../../../app/services.tsx";
import type { Draft } from "./unsavedDrawings.ts";
import { portable } from "./scene.ts";
export async function saveInline({ client, upload }: Services, d: Draft, name: string) {
  if (!d.id) throw Error();
  const params = { id: d.id };
  const note = await client.call("note-text", { params });
  const index = note.files.findIndex((f) => f.name === name);
  const old = note.files[index];
  if (!old) throw Error("This note no longer has the drawing.");
  if (d.scene.elements.some((e) => e.type === "image")) throw Error(S.drawing.inlinePhoto);
  const [file] = await upload([new File([portable({ ...d.scene, files: {} })], name)]);
  if (!file) throw Error();
  const files = note.files.slice();
  files[index] = { ...file, name };
  // Older readers can still show an ordinary picture. Tie it to these exact scene bytes.
  const picture = await (await loadDrawing()).pictures(d.scene);
  const [preview] = await upload([new File([await picture.png()], `drawing-${file.sha256}.png`, { type: "image/png" })]);
  if (!preview) throw Error();
  const previous = files.findIndex(
    (f) => ["png", "webp"].some((ext) => f.name === `drawing-${old.sha256}.${ext}`) && f.type.startsWith("image/"),
  );
  if (previous < 0) files.push(preview);
  else files[previous] = preview;
  const body = note.body.replaceAll(`cadenza-file:${old.sha256}`, `cadenza-file:${file.sha256}`);
  return client.call("note-save", { params, body: { body, files, base_version: d.version, save_id: d.retry } });
}
