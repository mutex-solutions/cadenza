/** Files to upload from anywhere in the app (the + menu, a drop or a paste); UploadHost shows the dialog for them. */
type Listener = (files: File[]) => void;
const listeners = new Set<Listener>();
/** Chosen before UploadHost was there, which loads after the first screen: it gets them as it comes. */
let early: File[] = [];

/** @internal Exported for its tests. */
export function requestUpload(files: File[]): void {
  if (!listeners.size) early = files;
  if (files.length) for (const f of listeners) f(files);
}

export function onUploadRequest(f: Listener): () => void {
  listeners.add(f);
  if (early.length) f(early);
  early = [];
  return () => listeners.delete(f);
}

/** Opens the file picker (or, with camera, the phone's camera); the chosen files go to the upload dialog. */
export function chooseFilesToUpload(camera = false): void {
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = !camera;
  if (camera) {
    input.accept = "image/*,video/*";
    input.setAttribute("capture", "environment");
  }
  input.addEventListener("change", () => requestUpload(input.files ? [...input.files] : []));
  input.click();
}
