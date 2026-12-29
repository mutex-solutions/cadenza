/** Hands a file to the system share sheet as the file itself, not as a link to it. */
import { Directory, File, Paths } from "expo-file-system";
import * as Sharing from "expo-sharing";
import { FILE_LIMIT_MS, orSay, PlainError, withTimeLimit } from "@cadenza/app-transport";
import { systemScreen } from "./systemScreen";

/** Downloads the file to share; returns where it is on the phone. */
export async function downloadToShare(url: string, name: string): Promise<string> {
  return orSay("Couldn't download the file. Check your connection and try again.", async () => {
    const dest = new File(Paths.cache, name);
    if (dest.exists) dest.delete();
    const file = await withTimeLimit(FILE_LIMIT_MS, (signal) => File.downloadFileAsync(url, dest, { signal }));
    return file.uri;
  });
}

/** Puts the bytes of a file to share on the phone; returns where they are. */
export async function writeToShare(data: Uint8Array, name: string): Promise<string> {
  return orSay("Couldn't put the file on this phone. Free up some space and try again.", async () => {
    const dest = new File(Paths.cache, name);
    if (dest.exists) dest.delete();
    await dest.write(data);
    return dest.uri;
  });
}

/** Opens the system share sheet for a downloaded file; it settles when the share sheet is gone. */
export async function shareFile(uri: string, name: string, type = "application/octet-stream"): Promise<void> {
  await orSay("Couldn't share the file. Try again.", () =>
    systemScreen(() => Sharing.shareAsync(uri, { mimeType: type, UTI: "public.data", dialogTitle: name })),
  );
}

/** The folder the reader picks to save in; undefined when they went back. */
export async function pickFolder(): Promise<Directory | undefined> {
  try {
    return await systemScreen(() => Directory.pickDirectoryAsync());
  } catch (e) {
    if (/cancel/i.test(String(e))) return undefined;
    throw new PlainError("Couldn't open your folders. Try again.", { cause: e });
  }
}

/** Puts a file that is on the phone into a folder; the phone gives it another name when that one is taken. */
export async function saveInto(folder: Directory, uri: string, name: string, type: string): Promise<void> {
  await orSay("Couldn't save the file there. Choose another folder and try again.", async () => {
    const dest = folder.createFile(name, type);
    await new File(uri).copy(dest, { overwrite: true });
  });
}

/**
 * Opens a file that is on the phone: in the system's viewer when it can show it (a PDF, a picture, text), else in the
 * share sheet, which offers the apps that take it.
 */
export async function openLocalFile(uri: string, name: string, type: string): Promise<void> {
  try {
    await systemScreen(() => new File(uri).preview({ title: name, mimeType: type }));
  } catch {
    const pdf = type === "application/pdf";
    await orSay("Couldn't open this file. Try again.", () =>
      systemScreen(() => Sharing.shareAsync(uri, { mimeType: type, UTI: pdf ? "com.adobe.pdf" : "public.data", dialogTitle: name })),
    );
  }
}
