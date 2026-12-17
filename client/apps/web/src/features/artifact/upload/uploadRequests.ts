/**
 * Files to upload, from anywhere in the app: the + menu's "Upload files",
 * a drop, or a paste. The UploadHost shows the upload dialog for them.
 */
type Listener = (files: File[]) => void;
const listeners = new Set<Listener>();

/** @internal Exported for its tests. */
export function requestUpload(files: File[]): void {
  if (files.length) for (const f of listeners) f(files);
}

export function onUploadRequest(f: Listener): () => void {
  listeners.add(f);
  return () => listeners.delete(f);
}

/** Opens the file picker; the chosen files go to the upload dialog. */
export function chooseFilesToUpload(): void {
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = true;
  input.addEventListener("change", () => requestUpload(input.files ? [...input.files] : []));
  input.click();
}
