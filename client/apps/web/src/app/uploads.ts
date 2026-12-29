/** What turns picked files into uploads: loaded with the first one, so the first page doesn't carry it. */
import { browserImageConverter, pngSize, sharpChoice, sharpPng, withExtension, type ImageConverter } from "@cadenza/app-state";
import { uploadFiles, type Client, type UploadItem, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/**
 * Content types the server stores for other files. A web page goes up as
 * text/html, so it opens sandboxed as the CLI's do; a CSV or TSV is
 * stored as a plain file and the viewer shows its first rows.
 * @internal Exported for its tests.
 */
export function storedType(file: File): string {
  if (file.type === "text/html" || /\.html?$/i.test(file.name)) return "text/html";
  if (file.type === "video/mp4") return "video/mp4";
  if (file.type === "application/pdf") return "application/pdf";
  if (file.type === "image/webp") return "image/webp";
  if (file.type === "image/jpeg") return "image/jpeg";
  if (file.type === "image/png") return "image/png";
  return "application/octet-stream";
}

/** A picture's type: what the browser says, or by its name when the browser says nothing. */
function pictureType(file: File): string | undefined {
  if (file.type.startsWith("image/")) return file.type;
  if (file.type && file.type !== "application/octet-stream") return undefined;
  const ext = /\.(png|jpe?g|webp|heic|heif)$/i.exec(file.name)?.[1]?.toLowerCase();
  return ext && `image/${ext}`;
}

async function keptSharp(file: File): Promise<Pick<UploadItem, "data" | "width" | "height"> | null> {
  const png = sharpPng(new Uint8Array(await file.arrayBuffer()));
  return png && { data: new Blob([png], { type: "image/png" }), ...pngSize(png) };
}

/**
 * Prepares picked files for upload. Photos are converted to WebP (max 2560 px,
 * plus a 640 px preview) on this device, or to JPEG where the browser can't
 * make WebP (older Safari). If conversion fails, the original is sent. A PNG
 * keeps its pixels when the account the client signs in to keeps pictures
 * sharp or when it can't become WebP: as JPEG it would lose what is see-through,
 * and a drawing's picture may not be one. It never goes up with its notes.
 */
export async function toUploadItems(files: File[], converter: ImageConverter, client: Client): Promise<UploadItem[]> {
  const out: UploadItem[] = [];
  const keepsSharp = sharpChoice(client);
  for (const f of files) {
    const type = pictureType(f);
    if (type) {
      const png = type === "image/png";
      let sharp = png && (await keepsSharp()) ? await keptSharp(f) : null;
      const img = await converter.toWebP(f).catch(() => null);
      if (png && img?.type !== "image/webp") sharp ??= await keptSharp(f);
      if (sharp) {
        out.push({ ...sharp, name: withExtension(f.name || "picture", "png"), type: "image/png", preview: img?.preview });
        continue;
      }
      if (img?.type === "image/webp" || img?.type === "image/jpeg") {
        const ext = img.type === "image/webp" ? "webp" : "jpg";
        const { full: data, type, preview, width, height } = img;
        out.push({ data, name: withExtension(f.name || "photo", ext), type, preview, width, height });
        continue;
      }
      if (png) throw new PlainError(`${f.name} couldn't be read as an image, so it wasn't uploaded.`);
    }
    out.push({ data: f, name: f.name || "file", type: storedType(f) });
  }
  return out;
}

interface SendOptions {
  converter?: ImageConverter;
  /** fetch for storing the files; defaults to the browser's. */
  fetch?: typeof fetch;
  onPart?: (part: number) => void;
  signal?: AbortSignal;
}

/** Converts picked files and stores them on the server the client signs in to; returns refs to send. */
export async function sendFiles(client: Client, files: File[], { converter, ...how }: SendOptions): Promise<FileRef[]> {
  if (!files.length) return [];
  return uploadFiles(client, await toUploadItems(files, converter ?? browserImageConverter(), client), how);
}
