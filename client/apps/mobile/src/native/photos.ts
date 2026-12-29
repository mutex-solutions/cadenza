import { orSay, PlainError } from "@cadenza/app-transport";
import { File, Paths } from "expo-file-system";
import * as ImagePicker from "expo-image-picker";
import { ImageManipulator, SaveFormat } from "expo-image-manipulator";
import { sharpPng } from "@cadenza/app-state";
import type { UploadItem } from "@cadenza/app-transport";
import type { PendingFile } from "../features/upload/uploads";
import { systemScreen } from "./systemScreen";
import { asPending, mediaTitle, splitMedia, type MediaUpload } from "../lib/media";
import { preparePhoto, type KeepSharp, type PhotoDeps } from "../lib/photo";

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
    if (!blob?.size) throw new PlainError("That file couldn't be read, so it wasn't added. Try adding it again.");
    return blob;
  },
  async measure(uri) {
    const ref = await ImageManipulator.manipulate(uri).renderAsync();
    return { width: ref.width, height: ref.height };
  },
};

const CAMERA_OFF = "Camera access is off. Turn it on in your phone's Settings to take a photo or video.";

/** Opens the camera or the library. Empty when cancelled. */
async function pick(source: "library" | "camera", what: ImagePicker.ImagePickerOptions): Promise<ImagePicker.ImagePickerAsset[]> {
  const camera = source === "camera";
  return orSay(camera ? "Couldn't open the camera. Try again." : "Couldn't open your photos. Try again.", async () => {
    if (camera && !(await ImagePicker.requestCameraPermissionsAsync()).granted) throw new PlainError(CAMERA_OFF);
    const opts = { quality: 1, allowsMultipleSelection: !camera, ...what };
    const res = await systemScreen(() => (camera ? ImagePicker.launchCameraAsync(opts) : ImagePicker.launchImageLibraryAsync(opts)));
    return res.canceled ? [] : res.assets;
  });
}

/** Lets the owner pick photos (or take one) and converts them to WebP (PNGs stay PNG when sharp says so). Empty when cancelled. */
export async function pickPhotos(source: "library" | "camera", sharp: KeepSharp): Promise<UploadItem[]> {
  const picked = await pick(source, { mediaTypes: ["images"], selectionLimit: 5 });
  return Promise.all(picked.map((p, i) => preparePhoto(p, i, photoDeps, sharp)));
}

/** Lets the person pick photos and videos, or take one: a minute of video at most. */
const pickAssets = (source: "library" | "camera") =>
  pick(source, {
    mediaTypes: ["images", "videos"],
    selectionLimit: 20,
    videoMaxDuration: 60,
    videoQuality: ImagePicker.UIImagePickerControllerQualityType.Medium,
  });

/**
 * Photos and videos from the camera or library: videos as they are, photos as WebP, PNGs left for the upload sheet to
 * convert.
 */
export async function pickMedia(source: "library" | "camera"): Promise<MediaUpload> {
  const assets = await pickAssets(source);
  if (!assets.length) return { files: [], photos: [] };
  const out = await splitMedia(assets, photoDeps);
  const title = mediaTitle(source, assets, out, new Date());
  return title ? { ...out, title } : out;
}

/** The same, to attach: nothing is converted before it goes up. */
export async function pickToAttach(source: "library" | "camera"): Promise<PendingFile[]> {
  const picked = asPending(await pickAssets(source));
  return picked.map((f) => (f.size === undefined ? { ...f, size: new File(f.uri).size } : f));
}
