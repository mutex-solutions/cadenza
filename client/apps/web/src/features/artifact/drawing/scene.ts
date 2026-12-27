// The portable scene keeps images inside. Only a server version refers to stored pictures.
import { PlainError } from "@cadenza/app-transport";
import { drawingLimit, embeddedPage, unsaveableShape } from "@cadenza/app-state/web";
import type { BinaryFiles, DataURL } from "@excalidraw/excalidraw/types";
import type { ExcalidrawElement, FileId } from "@excalidraw/excalidraw/element/types";
import type { FileRef } from "@cadenza/app-transport/api";
import type { Services } from "../../../app/services.tsx";
import { lean, mend } from "./shapes.ts";

export interface Scene {
  elements: readonly ExcalidrawElement[];
  files: BinaryFiles;
}
/** A reason in words for the reader. Its name lets the viewer tell it from a file store that doesn't answer. */
export class DrawingError extends PlainError {
  override name = "DrawingError";
}
const LIMITS = { shapes: 5000, pictures: 20, bytes: 2 * 1024 * 1024 };
function within(what: keyof typeof LIMITS, n: number) {
  if (n > LIMITS[what]) throw new DrawingError(drawingLimit(what, n, LIMITS[what]));
}
const LINKS = /^(https?:|mailto:)/i;
const PICTURES = /^data:image\/(png|jpeg|webp|gif);base64,/i;
/** The first shape the server would refuse, and what to say of it. */
export function unsaveable({ elements, files }: Scene): { id: string; words: string } | undefined {
  for (const e of elements) {
    const url = e.type === "image" && e.fileId ? files[e.fileId]?.dataURL : undefined;
    const what =
      e.type === "embeddable" || e.type === "iframe"
        ? e.link
          ? `The web page ${e.link}`
          : "A web page"
        : url && !PICTURES.test(url)
          ? `A picture of type ${(/^data:image\/(\w+)/i.exec(url)?.[1] ?? "unknown").toUpperCase()}`
          : e.link && !LINKS.test(e.link)
            ? `The link ${e.link}`
            : "";
    if (what) return { id: e.id, words: unsaveableShape(what) };
  }
}
export type Resolve = (hash: string) => Promise<string>;
function portable(scene: Scene) {
  return JSON.stringify({ type: "excalidraw", version: 2, appState: {}, ...scene });
}
/** The file of a version, refused in words when the server would refuse it. A full one leaves out what the editor fills in. */
export function sceneFile(scene: Scene, name = "drawing.excalidraw") {
  within("shapes", scene.elements.length);
  let file = new File([portable(scene)], name);
  if (file.size > LIMITS.bytes) file = new File([portable({ ...scene, elements: scene.elements.map(lean) })], name);
  within("bytes", file.size);
  return file;
}
export function download(scene: Scene) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([portable(scene)]));
  a.download = "drawing.excalidraw";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 0);
}
async function bytes(url: string) {
  const r = await fetch(url);
  if (!r.ok) throw Error();
  return r.blob();
}
export function data(blob: Blob) {
  return new Promise<DataURL>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result as DataURL);
    r.onerror = reject;
    r.readAsDataURL(blob);
  });
}
export async function readScene(input: FileRef | File, resolve: Resolve): Promise<Scene> {
  const local = input instanceof File;
  const blob = local ? input : await bytes(await resolve(input.sha256));
  const doc = JSON.parse(await blob.text()) as Scene & { type: string };
  if (Array.isArray(doc.elements) && doc.elements.some((e) => ["iframe", "embeddable"].includes(e.type)))
    throw new DrawingError(embeddedPage(input.name));
  if (doc.type !== "excalidraw" || !Array.isArray(doc.elements) || doc.elements.some((e) => e.link && !LINKS.test(e.link))) throw Error();
  const elements = mend(doc.elements);
  within("shapes", elements.length);
  const files = doc.files ?? {};
  within("pictures", Object.keys(files).length);
  for (const img of Object.values(files)) {
    if (!local && img.dataURL.startsWith("file:")) {
      const ref = input.drawing?.inside?.find((f) => f.sha256 === img.dataURL.slice(5));
      if (!ref) throw Error();
      img.dataURL = await data((await bytes(await resolve(ref.sha256))).slice(0, ref.size, ref.type));
      img.mimeType = ref.type as typeof img.mimeType;
    }
    if (!PICTURES.test(img.dataURL)) throw Error();
  }
  return { elements, files };
}
export async function storeScene(scene: Scene, upload: Services["upload"]) {
  const files: BinaryFiles = {};
  const inside: FileRef[] = [];
  const used = new Set(scene.elements.map((e) => e.type === "image" && e.fileId));
  const placed = Object.entries(scene.files).filter(([id]) => used.has(id as FileId));
  within("shapes", scene.elements.length);
  within("pictures", placed.length);
  for (const [id, img] of placed) {
    if (!PICTURES.test(img.dataURL)) throw Error();
    const binary = atob(img.dataURL.slice(img.dataURL.indexOf(",") + 1));
    const blob = new Blob([Uint8Array.from(binary, (c) => c.charCodeAt(0))], { type: img.dataURL.slice(5, img.dataURL.indexOf(";")) });
    const [ref] = await upload([new File([blob], `picture-${inside.length}.${blob.type.split("/")[1]}`, { type: blob.type })]);
    if (!ref) throw Error();
    inside.push(ref);
    files[id] = { ...img, dataURL: `file:${ref.sha256}` as DataURL };
  }
  const [file] = await upload([sceneFile({ ...scene, files })]);
  if (!file) throw Error();
  return { file, inside };
}
