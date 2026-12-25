// Sending picked files: photos made smaller here, then stored. It loads after the first screen (bundle budget).
import { browserImageConverter, withExtension, type ImageConverter } from "@cadenza/app-state";
import { uploadFiles, type Client, type UploadItem } from "@cadenza/app-transport";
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

/**
 * Prepares picked files for upload. Photos are converted to WebP (max 2560 px,
 * plus a 640 px preview) on this device, or to JPEG where the browser can't
 * make WebP (older Safari). If conversion fails, the original is sent.
 * @internal Exported for its tests.
 */
export async function toUploadItems(files: File[], converter: ImageConverter): Promise<UploadItem[]> {
  const out: UploadItem[] = [];
  for (const f of files) {
    if (f.type.startsWith("image/")) {
      try {
        const img = await converter.toWebP(f);
        if (img.type === "image/webp" || img.type === "image/jpeg") {
          const ext = img.type === "image/webp" ? "webp" : "jpg";
          out.push({ data: img.full, name: withExtension(f.name || "photo", ext), type: img.type, preview: img.preview });
          continue;
        }
      } catch {
        // Fall through and send the original.
      }
    }
    out.push({ data: f, name: f.name || "file", type: storedType(f) });
  }
  return out;
}

interface SendOptions {
  converter?: ImageConverter;
  /** fetch for storing the files; defaults to the browser's. */
  fetch?: typeof fetch;
}

/** Converts picked files and stores them on a server; returns refs to send. */
export async function sendFiles(client: Client, files: File[], o: SendOptions): Promise<FileRef[]> {
  return uploadFiles(client, await toUploadItems(files, o.converter ?? browserImageConverter()), { fetch: o.fetch });
}
