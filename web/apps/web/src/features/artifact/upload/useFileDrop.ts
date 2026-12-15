import { useEffect, useState } from "react";

function filesOf(list: FileList | null | undefined): File[] {
  return list ? [...list] : [];
}

/**
 * Drop or paste files anywhere to upload them (plan §5.2). Pasting into a
 * field still pastes text; only pasted files are taken. Returns whether files
 * are being dragged over the window, to show where they'd go.
 */
export function useFileDrop(onFiles: (files: File[]) => void, on = true): boolean {
  const [over, setOver] = useState(false);
  useEffect(() => {
    if (!on) return;
    const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
    const enter = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      setOver(true);
    };
    const leave = (e: DragEvent) => {
      if (!e.relatedTarget) setOver(false);
    };
    const drop = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      setOver(false);
      const files = filesOf(e.dataTransfer?.files);
      if (files.length) onFiles(files);
    };
    const paste = (e: ClipboardEvent) => {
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
  }, [onFiles, on]);
  return over;
}
