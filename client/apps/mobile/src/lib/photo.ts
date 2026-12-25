import { MAX_IMAGE_SIDE, PREVIEW_SIDE, WEBP_QUALITY, fitWithin, withExtension } from "@cadenza/app-state";
import type { UploadItem } from "@cadenza/app-transport";

/** A picked photo: a local file URI and its size. */
export interface PickedPhoto {
  uri: string;
  width: number;
  height: number;
  fileName?: string | null;
  mimeType?: string | null;
}

/** Whether the account the picture goes to keeps PNGs sharp (sharpChoice); asked only for a PNG. */
export type KeepSharp = () => Promise<boolean>;

interface SavedImage {
  uri: string;
  width: number;
  height: number;
}

/** Platform pieces, injected so the logic can be tested without a phone. */
export interface PhotoDeps {
  /** Resizes to exactly width x height and saves as WebP at the given quality (0-1). */
  toWebP(uri: string, width: number, height: number, quality: number): Promise<SavedImage>;
  /** The PNG with every pixel and frame as it was, without its notes; null when it can't be kept (sharpPng). */
  sharpPNG(uri: string): Promise<Blob | null>;
  /** Reads a local file as a Blob. */
  readBlob(uri: string): Promise<Blob>;
  /** The pixel size of an image file; needed for files shared in or picked in Files. */
  measure?(uri: string): Promise<{ width: number; height: number }>;
}

/**
 * The full and preview sizes for a photo.
 * @internal Exported for its tests.
 */
export function photoSizes(width: number, height: number) {
  return { full: fitWithin(width, height, MAX_IMAGE_SIDE), preview: fitWithin(width, height, PREVIEW_SIDE) };
}

/**
 * A file name for the converted photo.
 * @internal Exported for its tests.
 */
export function photoName(p: PickedPhoto, index: number, now: number = Date.now(), ext = "webp"): string {
  const base = p.fileName?.trim() || `photo-${now}-${index + 1}.jpg`;
  return withExtension(base.replace(/[\\/:*?"<>|]/g, "_"), ext);
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** The title of what the camera took, e.g. "Photo, 20 Dec 14:05" (a raw file name says nothing). */
export function cameraTitle(kind: "Photo" | "Video" | "Photos", at: Date): string {
  const two = (n: number) => String(n).padStart(2, "0");
  return `${kind}, ${at.getDate()} ${MONTHS[at.getMonth()]} ${two(at.getHours())}:${two(at.getMinutes())}`;
}

/** Image files the phone re-encodes before upload; GIF and SVG are left alone. */
const IMAGE_EXT = /\.(jpe?g|png|heic|heif|webp|tiff?|bmp)$/i;
const IMAGE_TYPE = /^image\/(jpeg|jpg|pjpeg|png|heic|heif|webp|tiff|bmp)$/i;

/**
 * Whether a picked or shared file is a photo to re-encode: by its type, or
 * by its name when the sharing app gave no useful type.
 */
export function isPhotoFile(mime: string | null | undefined, name: string): boolean {
  const m = (mime ?? "").toLowerCase().split(";")[0]?.trim() ?? "";
  if (m.startsWith("image/")) return IMAGE_TYPE.test(m);
  return IMAGE_EXT.test(name);
}

/** Whether a picture is a PNG: by its type, or by its name when the type says nothing. */
export function isPng(p: { mimeType?: string | null; name?: string | null }): boolean {
  const m = (p.mimeType ?? "").toLowerCase();
  return m.startsWith("image/") ? m === "image/png" : /\.png$/i.test(p.name ?? "");
}

/**
 * Prepares a photo that arrived as a file (Share → Cadenza from Photos or
 * another app, or Upload files) the way the in-app picker does: re-encoded
 * to WebP, or kept sharp as a PNG without its notes. Either way its EXIF and location stay
 * on the phone, and it is shown as an image.
 */
export async function preparePhotoFile(
  f: { uri: string; name: string; type?: string },
  deps: PhotoDeps,
  sharp: KeepSharp,
): Promise<UploadItem> {
  if (!deps.measure) throw new Error("This phone can't read images.");
  let size: { width: number; height: number };
  try {
    size = await deps.measure(f.uri);
  } catch {
    throw new Error(`${f.name} couldn't be read as an image, so it wasn't uploaded.`);
  }
  return preparePhoto({ uri: f.uri, width: size.width, height: size.height, fileName: f.name, mimeType: f.type }, 0, deps, sharp);
}

/** The picture as PNG, or null when it is no PNG, isn't to stay sharp or would be too big to store. */
async function sharpData(p: PickedPhoto, deps: PhotoDeps, sharp: KeepSharp): Promise<Blob | null> {
  if (!isPng({ mimeType: p.mimeType, name: p.fileName?.trim() || p.uri }) || !(await sharp())) return null;
  return deps.sharpPNG(p.uri);
}

/** Converts a picked photo to WebP (≤ 2560 px), or a PNG kept sharp to PNG, plus a 640 px preview, ready for uploadFiles. */
export async function preparePhoto(p: PickedPhoto, index: number, deps: PhotoDeps, sharp: KeepSharp): Promise<UploadItem> {
  const s = photoSizes(p.width, p.height);
  const png = await sharpData(p, deps, sharp);
  const full = png ?? (await deps.readBlob((await deps.toWebP(p.uri, s.full.width, s.full.height, WEBP_QUALITY)).uri));
  const preview = await deps.readBlob((await deps.toWebP(p.uri, s.preview.width, s.preview.height, WEBP_QUALITY)).uri);
  const name = photoName(p, index, Date.now(), png ? "png" : "webp");
  const { width, height } = png ? p : s.full;
  return { data: full, preview, name, type: png ? "image/png" : "image/webp", width, height };
}
