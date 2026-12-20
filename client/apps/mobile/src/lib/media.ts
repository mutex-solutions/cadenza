import type { UploadItem } from "@cadenza/app-transport";
import { storedType, type PendingFile } from "../features/upload/uploads";
import { cameraTitle, preparePhoto, preparePhotoFile, type PhotoDeps } from "./photo";

/** A photo or video the camera took or the library picker returned (the parts of an expo-image-picker asset the app reads). */
export interface PickedMedia {
  uri: string;
  type?: string | null;
  width: number;
  height: number;
  fileName?: string | null;
  mimeType?: string | null;
  fileSize?: number | null;
}

/** What Add uploads: videos as they are, photos converted to WebP like answers' photos. */
export interface MediaUpload {
  files: PendingFile[];
  photos: UploadItem[];
  /** The upload's title when a file name would say nothing (the camera's). */
  title?: string;
}

/** A video's file name: its own, or "video-<time>-<n>" with the extension its type implies. */
function videoName(m: PickedMedia, index: number, now: number): string {
  if (m.fileName?.trim()) return m.fileName.trim().replace(/[\\/:*?"<>|]/g, "_");
  const ext = /\.([A-Za-z0-9]{1,5})$/.exec(m.uri)?.[1]?.toLowerCase() ?? (m.mimeType === "video/mp4" ? "mp4" : "mov");
  return `video-${now}-${index + 1}.${ext}`;
}

/** The type a picked asset is, from its picker kind or its content type. */
function isVideo(m: PickedMedia): boolean {
  return m.type === "video" || (m.mimeType ?? "").startsWith("video/");
}

/** splitMedia turns picked photos and videos into what the upload sheet sends. */
export async function splitMedia(assets: PickedMedia[], deps: PhotoDeps, now: number = Date.now()): Promise<MediaUpload> {
  const files: PendingFile[] = [];
  const photos: UploadItem[] = [];
  for (const [i, m] of assets.entries()) {
    if (isVideo(m)) {
      const name = videoName(m, i, now);
      const mime = m.mimeType ?? (name.endsWith(".mp4") ? "video/mp4" : "video/quicktime");
      files.push({ uri: m.uri, name, type: storedType(mime), size: m.fileSize ?? undefined });
    } else {
      photos.push(await preparePhoto({ uri: m.uri, width: m.width, height: m.height, fileName: m.fileName ?? null }, i, deps));
    }
  }
  return { files, photos };
}

/** The title of what the camera took: "Photo, 20 Dec 14:05", or "Video, …" for a video. */
export function cameraUploadTitle(m: MediaUpload, at: Date): string {
  if (m.files.length && !m.photos.length) return cameraTitle("Video", at);
  return cameraTitle(m.photos.length + m.files.length > 1 ? "Photos" : "Photo", at);
}

/** One picked or shared file as an upload item: a photo re-encoded without its metadata, anything else as it is. */
export async function readPending(f: PendingFile, deps: PhotoDeps): Promise<UploadItem> {
  if (f.photo) return preparePhotoFile(f, deps);
  return { data: await deps.readBlob(f.uri), name: f.name, type: f.type };
}
