import * as DocumentPicker from "expo-document-picker";
import type { UploadItem } from "@cadenza/app-transport";
import { storedType, type PendingFile } from "../features/upload/uploads";

/** Lets the owner pick one or more files. Empty when cancelled. */
export async function pickFiles(): Promise<PendingFile[]> {
  const res = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
  if (res.canceled) return [];
  return res.assets.map((a) => ({ uri: a.uri, name: a.name, type: storedType(a.mimeType), size: a.size }));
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
