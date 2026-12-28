/** Files to upload from anywhere in the app (the + menu, a drop or a paste); UploadHost shows the dialog for them. */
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
