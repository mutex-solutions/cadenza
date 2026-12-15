import { useCallback, useEffect, useRef, useState } from "react";

/** A short message after an action, with Undo when the action can be undone (plan §5.4). */
export interface ToastState {
  text: string;
  undo?: () => void | Promise<void>;
}

const SHOW_MS = 6000;

/**
 * The message line and its Undo. Ctrl Z (or ⌘ Z) undoes the last action while
 * its message shows, except while typing in a field.
 */
export function useToast() {
  const [toast, setToast] = useState<ToastState | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const show = useCallback((text: string, undo?: ToastState["undo"]) => {
    clearTimeout(timer.current);
    setToast({ text, undo });
    timer.current = setTimeout(() => setToast(null), SHOW_MS);
  }, []);

  const runUndo = useCallback(() => {
    const u = toast?.undo;
    setToast(null);
    if (u) void Promise.resolve(u()).catch((e: unknown) => show(e instanceof Error ? e.message : String(e)));
  }, [toast, show]);

  useEffect(() => {
    if (!toast?.undo) return;
    const onKey = (e: KeyboardEvent) => {
      const typing = (e.target as HTMLElement | null)?.closest?.("input, textarea, [contenteditable]");
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z" && !typing) {
        e.preventDefault();
        runUndo();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [toast, runUndo]);

  useEffect(() => () => clearTimeout(timer.current), []);

  return { toast, show, runUndo };
}
