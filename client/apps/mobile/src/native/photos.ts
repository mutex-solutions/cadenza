import { File, Paths } from "expo-file-system";
import * as ImagePicker from "expo-image-picker";
import { ImageManipulator, SaveFormat } from "expo-image-manipulator";
import { sharpPng } from "@cadenza/app-state";
import type { UploadItem } from "@cadenza/app-transport";
import { mediaTitle, splitMedia, type MediaUpload } from "../lib/media";
import { preparePhoto, type KeepSharp, type PhotoDeps, type PickedPhoto } from "../lib/photo";

/** Prepares and reads images on the phone. ImageManipulator writes a new file with no EXIF or location; so does sharpPNG. */
export const photoDeps: PhotoDeps = {
  async toWebP(uri, width, height, quality) {
    const ref = await ImageManipulator.manipulate(uri).resize({ width, height }).renderAsync();
    const out = await ref.saveAsync({ format: SaveFormat.WEBP, compress: quality });
    return { uri: out.uri, width: out.width, height: out.height };
  },
  async sharpPNG(uri) {
    const png = sharpPng(await new File(uri).bytes());
    if (!png) return null;
    // React Native makes a Blob from a file, not from bytes.
    const copy = new File(Paths.cache, `sharp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}.png`);
    try {
      await copy.write(png);
      return await photoDeps.readBlob(copy.uri);
    } finally {
      if (copy.exists) copy.delete();
    }
  },
  async readBlob(uri) {
    const res = await fetch(uri);
    // A file that isn't there answers 404 with an error text as its body: that is not the file.
    const blob = res.ok ? await res.blob() : undefined;
    if (!blob?.size) throw new Error("That file couldn't be read, so it wasn't added. Try adding it again.");
    return blob;
  },
  async measure(uri) {
    const ref = await ImageManipulator.manipulate(uri).renderAsync();
    return { width: ref.width, height: ref.height };
  },
};

const CAMERA_OFF = "Camera access is off. Turn it on in your phone's Settings to take a photo or video.";

/** Lets the owner pick photos (or take one) and converts them to WebP (PNGs stay PNG when sharp says so). Empty when cancelled. */
export async function pickPhotos(source: "library" | "camera", sharp: KeepSharp): Promise<UploadItem[]> {
  const opts: ImagePicker.ImagePickerOptions = {
    mediaTypes: ["images"],
    quality: 1,
    allowsMultipleSelection: source === "library",
    selectionLimit: 5,
  };
  let res: ImagePicker.ImagePickerResult;
  if (source === "camera") {
    const perm = await ImagePicker.requestCameraPermissionsAsync();
    if (!perm.granted) throw new Error(CAMERA_OFF);
    res = await ImagePicker.launchCameraAsync(opts);
  } else {
    res = await ImagePicker.launchImageLibraryAsync(opts);
  }
  if (res.canceled) return [];
  const picked: PickedPhoto[] = res.assets.map((a) => ({
    uri: a.uri,
    width: a.width,
    height: a.height,
    fileName: a.fileName ?? null,
    mimeType: a.mimeType,
  }));
  return Promise.all(picked.map((p, i) => preparePhoto(p, i, photoDeps, sharp)));
}

/**
 * Photos and videos from the camera or library: videos as they are (a minute at most from the camera, to stay
 * under the upload limit), photos as WebP, PNGs left for the upload sheet to convert.
 */
export async function pickMedia(source: "library" | "camera"): Promise<MediaUpload> {
  const opts: ImagePicker.ImagePickerOptions = {
    mediaTypes: ["images", "videos"],
    quality: 1,
    allowsMultipleSelection: source === "library",
    selectionLimit: 20,
    videoMaxDuration: 60,
    videoQuality: ImagePicker.UIImagePickerControllerQualityType.Medium,
  };
  let res: ImagePicker.ImagePickerResult;
  if (source === "camera") {
    const perm = await ImagePicker.requestCameraPermissionsAsync();
    if (!perm.granted) throw new Error(CAMERA_OFF);
    res = await ImagePicker.launchCameraAsync(opts);
  } else {
    res = await ImagePicker.launchImageLibraryAsync(opts);
  }
  if (res.canceled) return { files: [], photos: [] };
  const out = await splitMedia(res.assets, photoDeps);
  const title = mediaTitle(source, res.assets, out, new Date());
  return title ? { ...out, title } : out;
}
