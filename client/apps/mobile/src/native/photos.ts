import * as ImagePicker from "expo-image-picker";
import { ImageManipulator, SaveFormat } from "expo-image-manipulator";
import type { UploadItem } from "@cadenza/app-transport";
import { cameraUploadTitle, splitMedia, type MediaUpload } from "../lib/media";
import { preparePhoto, type PhotoDeps, type PickedPhoto } from "../lib/photo";

/** Re-encodes and reads images on the phone. ImageManipulator writes a new file with no EXIF or location. */
export const photoDeps: PhotoDeps = {
  async toWebP(uri, width, height, quality) {
    const ref = await ImageManipulator.manipulate(uri).resize({ width, height }).renderAsync();
    const out = await ref.saveAsync({ format: SaveFormat.WEBP, compress: quality });
    return { uri: out.uri, width: out.width, height: out.height };
  },
  async readBlob(uri) {
    const res = await fetch(uri);
    return res.blob();
  },
  async measure(uri) {
    const ref = await ImageManipulator.manipulate(uri).renderAsync();
    return { width: ref.width, height: ref.height };
  },
};

const CAMERA_OFF = "Camera access is off. Turn it on in your phone's Settings to take a photo or video.";

/** Lets the owner pick photos (or take one) and converts them to WebP. Empty when cancelled. */
export async function pickPhotos(source: "library" | "camera"): Promise<UploadItem[]> {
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
  const picked: PickedPhoto[] = res.assets.map((a) => ({ uri: a.uri, width: a.width, height: a.height, fileName: a.fileName ?? null }));
  return Promise.all(picked.map((p, i) => preparePhoto(p, i, photoDeps)));
}

/**
 * Add → Take a photo or video, or Add → Photo library: photos and videos to
 * upload. Videos go as they are (up to a minute from the camera, so a
 * phone's video stays under the upload limit); photos become WebP.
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
  return source === "camera" ? { ...out, title: cameraUploadTitle(out, new Date()) } : out;
}
