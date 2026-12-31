import { useEffect, useState } from "react";

function filesOf(list: FileList | null | undefined): File[] {
  return list ? [...list] : [];
}

/** Of what is dropped the files, without the folders: a browser lists a folder as a file that can't be read. */
function withoutFolders({ items, files }: DataTransfer): File[] {
  const dropped = [...(items ?? [])].filter((i) => i.kind === "file");
  if (!dropped.some((i) => i.webkitGetAsEntry?.()?.isDirectory)) return filesOf(files);
  return dropped.flatMap((i) => (i.webkitGetAsEntry()?.isDirectory ? [] : (i.getAsFile() ?? [])));
}

/**
 * Drop or paste files anywhere to upload them; pasting into a field still pastes text. Returns whether files are
 * being dragged over the window. With pastes off, what is pasted stays with the field it is pasted into.
 * onFolder hears that a folder was dropped, which is then not among the files.
 */
export function useFileDrop(onFiles: (files: File[]) => void, pastes = true, onFolder?: () => void): boolean {
  const [over, setOver] = useState(false);
  useEffect(() => {
    const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
    const enter = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      // A form that takes files itself is under the pointer: the cover goes, and the form gets the next events.
      const under = document.elementsFromPoint?.(e.clientX, e.clientY) ?? [];
      setOver(!under.some((el) => el.closest("[data-takes-files]")));
    };
    const leave = (e: DragEvent) => {
      if (!e.relatedTarget) setOver(false);
    };
    const drop = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      setOver(false);
      // The page took them, as a canvas does with a picture.
      if (e.defaultPrevented) return;
      e.preventDefault();
      const all = filesOf(e.dataTransfer?.files);
      const files = onFolder && e.dataTransfer ? withoutFolders(e.dataTransfer) : all;
      if (files.length < all.length) onFolder?.();
      if (files.length) onFiles(files);
    };
    const paste = (e: ClipboardEvent) => {
      if (!pastes || e.defaultPrevented) return;
      const files = filesOf(e.clipboardData?.files);
      if (!files.length) return;
      e.preventDefault();
      onFiles(files);
    };
    window.addEventListener("dragover", enter);
    window.addEventListener("dragleave", leave);
    window.addEventListener("drop", drop);
    window.addEventListener("paste", paste);
    return () => {
      window.removeEventListener("dragover", enter);
      window.removeEventListener("dragleave", leave);
      window.removeEventListener("drop", drop);
      window.removeEventListener("paste", paste);
    };
  }, [onFiles, pastes, onFolder]);
  return over;
}
