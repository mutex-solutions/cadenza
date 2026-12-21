/** Hands a file at a signed link to the system share sheet as the file itself, not as a link to it. */
import { File, Paths } from "expo-file-system";
import * as Sharing from "expo-sharing";

export async function shareFileFromUrl(url: string, name: string): Promise<void> {
  const dest = new File(Paths.cache, name);
  if (dest.exists) dest.delete();
  const file = await File.downloadFileAsync(url, dest);
  await Sharing.shareAsync(file.uri, { mimeType: "application/octet-stream", UTI: "public.data", dialogTitle: name });
}
