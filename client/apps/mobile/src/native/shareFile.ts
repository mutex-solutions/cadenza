/** Hands a file to the system share sheet as the file itself, not as a link to it. */
import { File, Paths } from "expo-file-system";
import * as Sharing from "expo-sharing";
import { FILE_LIMIT_MS, withTimeLimit } from "@cadenza/app-transport";

/** Downloads the file to share; returns where it is on the phone. */
export async function downloadToShare(url: string, name: string): Promise<string> {
  const dest = new File(Paths.cache, name);
  if (dest.exists) dest.delete();
  const file = await withTimeLimit(FILE_LIMIT_MS, (signal) => File.downloadFileAsync(url, dest, { signal }));
  return file.uri;
}

/** Opens the system share sheet for a downloaded file; it settles when the share sheet is gone. */
export async function shareFile(uri: string, name: string): Promise<void> {
  await Sharing.shareAsync(uri, { mimeType: "application/octet-stream", UTI: "public.data", dialogTitle: name });
}

/**
 * Opens a file that is on the phone: in the system's viewer when it can show it (a PDF, a picture, text), else in the
 * share sheet, which offers the apps that take it.
 */
export async function openLocalFile(uri: string, name: string, type: string): Promise<void> {
  try {
    await new File(uri).preview({ title: name, mimeType: type });
  } catch {
    const pdf = type === "application/pdf";
    await Sharing.shareAsync(uri, { mimeType: type, UTI: pdf ? "com.adobe.pdf" : "public.data", dialogTitle: name });
  }
}
