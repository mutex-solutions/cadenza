/** Hands a file to the system share sheet as the file itself, not as a link to it. */
import { File, Paths } from "expo-file-system";
import * as Sharing from "expo-sharing";

/** Downloads the file to share; returns where it is on the phone. */
export async function downloadToShare(url: string, name: string): Promise<string> {
  const dest = new File(Paths.cache, name);
  if (dest.exists) dest.delete();
  const file = await File.downloadFileAsync(url, dest);
  return file.uri;
}

/** Opens the system share sheet for a downloaded file; it settles when the share sheet is gone. */
export async function shareFile(uri: string, name: string): Promise<void> {
  await Sharing.shareAsync(uri, { mimeType: "application/octet-stream", UTI: "public.data", dialogTitle: name });
}

/** Opens a file kept on the phone in the system's sheet, which shows a PDF and offers the apps that open the rest. */
export async function openKeptFile(uri: string, type: string): Promise<void> {
  const pdf = type === "application/pdf";
  await Sharing.shareAsync(uri, { mimeType: type, UTI: pdf ? "com.adobe.pdf" : "public.data" });
}
