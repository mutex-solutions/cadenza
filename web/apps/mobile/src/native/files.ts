import * as DocumentPicker from "expo-document-picker";
import type { UploadItem } from "@cadenza/app-transport";
import { storedType, type PendingFile } from "../features/upload/uploads";
import { pickPhotos } from "./photos";

/** Lets the owner pick one or more files. Empty when cancelled. */
export async function pickFiles(): Promise<PendingFile[]> {
  const res = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
  if (res.canceled) return [];
  return res.assets.map((a) => ({ uri: a.uri, name: a.name, type: storedType(a.mimeType), size: a.size }));
}

/** Takes a photo (converted to WebP like answers' photos). */
export async function takePhoto(): Promise<UploadItem[]> {
  return pickPhotos("camera");
}

/** Reads picked or shared files into upload items. */
export async function readFiles(files: PendingFile[]): Promise<UploadItem[]> {
  return Promise.all(
    files.map(async (f) => {
      const res = await fetch(f.uri);
      return { data: await res.blob(), name: f.name, type: f.type };
    }),
  );
}
