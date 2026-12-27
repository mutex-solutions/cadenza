import { PlainError, type UploadItem } from "@cadenza/app-transport";
import { storedType, type PendingFile } from "../features/upload/uploads";
import { cameraTitle, isPng, photoName, preparePhoto, preparePhotoFile, type KeepSharp, type PhotoDeps } from "./photo";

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

/**
 * What Add uploads: videos as they are, photos converted to WebP like answers' photos. PNGs wait among the files: how
 * they are stored is up to the account they go to, chosen later in the upload sheet.
 */
export interface MediaUpload {
  files: PendingFile[];
  photos: UploadItem[];
  /** The upload's title when a file name would say nothing. */
  title?: string;
}

/** A video's file name: its own, or "video-<time>-<n>" with the extension its type implies. */
function videoName(m: PickedMedia, index: number, now: number): string {
  if (m.fileName?.trim()) return m.fileName.trim().replace(/[\\/:*?"<>|]/g, "_");
  const ext = /\.([A-Za-z0-9]{1,5})$/.exec(m.uri)?.[1]?.toLowerCase() ?? (m.mimeType === "video/mp4" ? "mp4" : "mov");
  return `video-${now}-${index + 1}.${ext}`;
}

function isVideo(m: PickedMedia): boolean {
  return m.type === "video" || (m.mimeType ?? "").startsWith("video/");
}

/** What the picker or the camera gave, as files to attach. A photo is made ready when it goes up. */
export function asPending(assets: readonly PickedMedia[], now: number = Date.now()): PendingFile[] {
  return assets.map((m, i) => {
    const size = m.fileSize ?? undefined;
    if (isVideo(m)) {
      const name = videoName(m, i, now);
      return { uri: m.uri, name, type: storedType(m.mimeType ?? (name.endsWith(".mp4") ? "video/mp4" : "video/quicktime"), name), size };
    }
    const png = isPng({ mimeType: m.mimeType, name: m.fileName?.trim() || m.uri });
    const name = photoName(m, i, now, png ? "png" : (/\.([A-Za-z0-9]{1,5})$/.exec(m.fileName?.trim() || m.uri)?.[1] ?? "jpg"));
    return { uri: m.uri, name, type: storedType(m.mimeType, name), size, photo: true };
  });
}

/** A PNG never comes here (splitMedia keeps it for later), so nobody has to be asked. */
const notSharp = () => Promise.resolve(false);

/** splitMedia turns picked photos and videos into what the upload sheet sends. */
export async function splitMedia(assets: PickedMedia[], deps: PhotoDeps, now: number = Date.now()): Promise<MediaUpload> {
  const files: PendingFile[] = [];
  const photos: UploadItem[] = [];
  for (const [i, m] of assets.entries()) {
    if (isVideo(m)) {
      const name = videoName(m, i, now);
      const mime = m.mimeType ?? (name.endsWith(".mp4") ? "video/mp4" : "video/quicktime");
      files.push({ uri: m.uri, name, type: storedType(mime, name), size: m.fileSize ?? undefined });
    } else if (isPng({ mimeType: m.mimeType, name: m.fileName?.trim() || m.uri })) {
      const name = m.fileName?.trim().replace(/[\\/:*?"<>|]/g, "_") || `photo-${now}-${i + 1}.png`;
      files.push({ uri: m.uri, name, type: "image/png", size: m.fileSize ?? undefined, photo: true });
    } else {
      photos.push(await preparePhoto({ uri: m.uri, width: m.width, height: m.height, fileName: m.fileName ?? null }, i, deps, notSharp));
    }
  }
  return { files, photos };
}

/** "Photo, 20 Dec 14:05", or "Video, …" for a video. */
function timeTitle(m: MediaUpload, at: Date): string {
  if (m.files.length && !m.photos.length && !m.files.some((f) => f.photo)) return cameraTitle("Video", at);
  return cameraTitle(m.photos.length + m.files.length > 1 ? "Photos" : "Photo", at);
}

/** True for a file name the phone made up: no name, a bare number (Android's picker) or an id. */
function madeUpName(name: string | null | undefined): boolean {
  const stem = (name ?? "").trim().replace(/\.[A-Za-z0-9]{1,5}$/, "");
  return !/[A-Za-z]/.test(stem) || /^[0-9a-f]{8}(-[0-9a-f]{4,}){2,}$/i.test(stem);
}

/**
 * The upload's title when the file name would say nothing: the time, for what the camera took and for library
 * photos the phone only numbered. A photo with a name of its own keeps it.
 */
export function mediaTitle(source: "library" | "camera", assets: PickedMedia[], m: MediaUpload, at: Date): string | undefined {
  return source === "camera" || madeUpName(assets[0]?.fileName) ? timeTitle(m, at) : undefined;
}

/**
 * One picked or shared file as an upload item: a photo re-encoded without its metadata (a PNG stays one when sharp
 * says so), anything else as it is.
 * It fails when the file can't be read whole.
 */
export async function readPending(f: PendingFile, deps: PhotoDeps, sharp: KeepSharp): Promise<UploadItem> {
  if (f.photo) return preparePhotoFile(f, deps, sharp);
  const data = await deps.readBlob(f.uri).catch(() => undefined);
  if (!data || data.size < (f.size ?? 1)) throw new PlainError(`${f.name} couldn't be read, so it wasn't uploaded. Try adding it again.`);
  return { data, name: f.name, type: f.type };
}
