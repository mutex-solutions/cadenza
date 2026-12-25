import * as DocumentPicker from "expo-document-picker";
import type { UploadItem } from "@cadenza/app-transport";
import { readPending } from "../lib/media";
import { isPhotoFile, type KeepSharp } from "../lib/photo";
import { storedType, type PendingFile } from "../features/upload/uploads";
import { photoDeps } from "./photos";

/** Lets the owner pick one or more files. Empty when cancelled. */
export async function pickFiles(): Promise<PendingFile[]> {
  const res = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
  if (res.canceled) return [];
  return res.assets.map((a) => ({
    uri: a.uri,
    name: a.name,
    type: storedType(a.mimeType, a.name),
    size: a.size,
    ...(isPhotoFile(a.mimeType, a.name) ? { photo: true } : {}),
  }));
}

/** Reads picked or shared files into upload items; photos are re-encoded without their metadata, PNGs as sharp says. */
export async function readFiles(files: PendingFile[], sharp: KeepSharp): Promise<UploadItem[]> {
  return Promise.all(files.map((f) => readPending(f, photoDeps, sharp)));
}
