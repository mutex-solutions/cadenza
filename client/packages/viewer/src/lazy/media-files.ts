/** Getting an opened file out of the browser: saving it, handing it to another app, copying a picture. */
import type { FileRef } from "@cadenza/app-transport/api";

/** The browser takes no more than this from a page at once (Chrome's limit for sharing). */
const HAND_OVER_MAX = 50 * 1024 * 1024;

/** The file itself. Again past the browser's cache: what a picture left there may not be readable for a script. */
export async function fileOf(url: string, f: FileRef): Promise<File> {
  const get = async (cache: RequestCache) => {
    const r = await fetch(url, { cache });
    if (!r.ok) throw new Error(String(r.status));
    return r.blob();
  };
  const blob = await get("default").catch(() => get("reload"));
  return new File([blob], f.name, { type: f.type });
}

export function canHandOver(nav: Navigator, f: FileRef): boolean {
  if (f.size > HAND_OVER_MAX || typeof nav.canShare !== "function") return false;
  try {
    return nav.canShare({ files: [new File([""], f.name, { type: f.type })] });
  } catch {
    return false;
  }
}

/** Opens the system's sheet. "again": the browser wants a new press, as getting the file took too long. */
export async function handOver(nav: Navigator, file: File): Promise<"done" | "again"> {
  try {
    await nav.share({ files: [file] });
  } catch (e) {
    const name = (e as { name?: string } | null)?.name;
    if (name === "NotAllowedError") return "again";
    // The reader closed the sheet.
    if (name !== "AbortError") throw e;
  }
  return "done";
}

export function canCopy(nav: Navigator, f: FileRef): boolean {
  return f.type.startsWith("image/") && typeof ClipboardItem === "function" && typeof nav.clipboard?.write === "function";
}

/** Browsers take only PNG. The file is a promise: the press must reach the clipboard before it is here. */
export async function copyPicture(nav: Navigator, doc: Document, file: Promise<File>): Promise<void> {
  const png = file.then((f) => (f.type === "image/png" ? f : asPng(doc, f)));
  await nav.clipboard.write([new ClipboardItem({ "image/png": png })]);
}

async function asPng(doc: Document, file: Blob): Promise<Blob> {
  const drawn = await createImageBitmap(file);
  const canvas = doc.createElement("canvas");
  canvas.width = drawn.width;
  canvas.height = drawn.height;
  canvas.getContext("2d")?.drawImage(drawn, 0, 0);
  return new Promise((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("no picture"))), "image/png");
  });
}

/** Saves under the file's own name. A picture's link opens it instead of saving, so its bytes are saved. */
export async function save(doc: Document, url: string, f: FileRef): Promise<void> {
  if (!f.type.startsWith("image/")) return press(doc, url, f.name);
  const own = URL.createObjectURL(await fileOf(url, f));
  press(doc, own, f.name);
  setTimeout(() => URL.revokeObjectURL(own), 60_000);
}

function press(doc: Document, url: string, name: string): void {
  const a = doc.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
}

/** Whether something of the picture is see-through; also when the browser doesn't let a script look. */
export function seeThrough(doc: Document, img: HTMLImageElement, type: string): boolean {
  if (type !== "image/png" && type !== "image/webp") return false;
  const side = 64;
  const canvas = doc.createElement("canvas");
  canvas.width = canvas.height = side;
  try {
    const on = canvas.getContext("2d");
    if (!on) return true;
    on.drawImage(img, 0, 0, side, side);
    const { data } = on.getImageData(0, 0, side, side);
    for (let i = 3; i < data.length; i += 4) if ((data[i] ?? 255) < 250) return true;
    return false;
  } catch {
    return true;
  }
}
