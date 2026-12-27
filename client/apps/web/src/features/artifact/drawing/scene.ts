// The portable scene keeps images inside. Only a server version refers to stored pictures.
import { embeddedPage } from "@cadenza/app-state/web";
import type { BinaryFiles, DataURL } from "@excalidraw/excalidraw/types";
import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";
import type { FileRef } from "@cadenza/app-transport/api";
import type { Services } from "../../../app/services.tsx";

export interface Scene {
  elements: readonly ExcalidrawElement[];
  files: BinaryFiles;
}
export type Resolve = (hash: string) => Promise<string>;
export function portable(scene: Scene) {
  return JSON.stringify({ type: "excalidraw", version: 2, appState: {}, ...scene });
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
    throw Error(embeddedPage(input.name));
  if (
    doc.type !== "excalidraw" ||
    !Array.isArray(doc.elements) ||
    doc.elements.length > 5000 ||
    doc.elements.some((e) => e.link && !/^(https?:|mailto:)/i.test(e.link))
  )
    throw Error();
  const files = doc.files ?? {};
  if (Object.keys(files).length > 20) throw Error();
  for (const img of Object.values(files)) {
    if (!local && img.dataURL.startsWith("file:")) {
      const ref = input.drawing?.inside?.find((f) => f.sha256 === img.dataURL.slice(5));
      if (!ref) throw Error();
      img.dataURL = await data((await bytes(await resolve(ref.sha256))).slice(0, ref.size, ref.type));
      img.mimeType = ref.type as typeof img.mimeType;
    }
    if (!/^data:image\/(png|jpeg|webp|gif);base64,/i.test(img.dataURL)) throw Error();
  }
  return { elements: doc.elements, files };
}
export async function storeScene(scene: Scene, upload: Services["upload"]) {
  const files: BinaryFiles = {};
  const inside: FileRef[] = [];
  for (const [id, img] of Object.entries(scene.files)) {
    if (!scene.elements.some((e) => e.type === "image" && e.fileId === id)) continue;
    if (!/^data:image\/(png|jpeg|webp|gif);base64,/i.test(img.dataURL)) throw Error();
    const binary = atob(img.dataURL.slice(img.dataURL.indexOf(",") + 1));
    const blob = new Blob([Uint8Array.from(binary, (c) => c.charCodeAt(0))], { type: img.dataURL.slice(5, img.dataURL.indexOf(";")) });
    const [ref] = await upload([new File([blob], `picture-${inside.length}.${blob.type.split("/")[1]}`, { type: blob.type })]);
    if (!ref) throw Error();
    inside.push(ref);
    files[id] = { ...img, dataURL: `file:${ref.sha256}` as DataURL };
  }
  const [file] = await upload([new File([portable({ ...scene, files })], "drawing.excalidraw")]);
  if (!file) throw Error();
  return { file, inside };
}
