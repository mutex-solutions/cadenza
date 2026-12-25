import { useCallback, useEffect, useRef, useState } from "react";
import type { Shell } from "./shell";

/** @internal Exported for its tests. */
export const TOAST_MS = 5000;

/** The app's message at the bottom: a new one replaces the old, and it goes by itself. */
export function useToast(): { toast: { text: string; undo?: () => void } | null; show: Shell["toast"]; hide: () => void } {
  const [toast, setToast] = useState<{ text: string; undo?: () => void } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const hide = useCallback(() => setToast(null), []);
  const show = useCallback<Shell["toast"]>(
    (text, undo, ms = TOAST_MS) => {
      clearTimeout(timer.current);
      setToast({ text, undo });
      timer.current = setTimeout(hide, ms);
    },
    [hide],
  );
  useEffect(() => () => clearTimeout(timer.current), []);
  return { toast, show, hide };
}
