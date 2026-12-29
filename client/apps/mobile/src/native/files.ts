import * as DocumentPicker from "expo-document-picker";
import { File } from "expo-file-system";
import { orSay, type UploadItem } from "@cadenza/app-transport";
import { readPending } from "../lib/media";
import { isPhotoFile, type KeepSharp, type PhotoDeps } from "../lib/photo";
import { storedType, type PendingFile } from "../features/upload/uploads";
import { photoDeps } from "./photos";
import { systemScreen } from "./systemScreen";

/** Lets the owner pick one or more files. Empty when cancelled. */
export async function pickFiles(): Promise<PendingFile[]> {
  const res = await orSay("Couldn't open your files. Try again.", () =>
    systemScreen(() => DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true })),
  );
  if (res.canceled) return [];
  return res.assets.map((a) => ({
    uri: a.uri,
    name: a.name,
    type: storedType(a.mimeType, a.name),
    size: a.size,
    ...(isPhotoFile(a.mimeType, a.name) ? { photo: true } : {}),
  }));
}

const UNREAD = "Couldn't read the file. Try adding it again.";

/**
 * React Native gives a Blob's bytes only as base64 text, which takes seconds for a large file and stops the app
 * meanwhile. The file itself gives them at once.
 */
const deps: PhotoDeps = {
  ...photoDeps,
  readBlob: async (uri) =>
    Object.assign(await photoDeps.readBlob(uri), { arrayBuffer: () => orSay(UNREAD, () => new File(uri).arrayBuffer()) }),
};

/** Reads picked or shared files into upload items; photos are re-encoded without their metadata, PNGs as sharp says. */
export async function readFiles(files: PendingFile[], sharp: KeepSharp): Promise<UploadItem[]> {
  return orSay(UNREAD, () => Promise.all(files.map((f) => readPending(f, deps, sharp))));
}
