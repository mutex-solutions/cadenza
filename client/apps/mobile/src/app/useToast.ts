/** The one message at the bottom of the app, and how long it stays. */
import { useCallback, useRef, useState } from "react";
import { AccessibilityInfo } from "react-native";
import type { Shell } from "./shell";

/** @internal */
export const TOAST_MS = 5000;

interface ToastState {
  id: number;
  text: string;
  undo?: () => void;
  /** Set on one that stays until it is closed. */
  close?: () => void;
}

export function useToast() {
  const [toast, setToast] = useState<ToastState | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const last = useRef(0);
  // ms is how long it stays for someone who sees it; with a screen reader a message with Undo has no timer at all.
  const show = useCallback<Shell["toast"]>((text, undo, ms = TOAST_MS) => {
    const id = ++last.current;
    const hide = () => setToast((now) => (now?.id === id ? null : now));
    const undoAndHide = () => {
      undo?.();
      hide();
    };
    setToast({ id, text, undo: undo && undoAndHide });
    // Said, not a live region: TalkBack stays silent about a live view that has just been added.
    AccessibilityInfo.announceForAccessibilityWithOptions(text, { queue: true });
    clearTimeout(timer.current);
    timer.current = setTimeout(hide, ms);
    if (!undo) return;
    // With a screen reader on, Undo comes after the whole screen, any number of swipes away: no time is long enough.
    void AccessibilityInfo.isScreenReaderEnabled().then(
      (on) => {
        if (!on || last.current !== id) return;
        clearTimeout(timer.current);
        setToast((now) => now && { ...now, close: hide });
      },
      () => undefined,
    );
  }, []);
  return { toast, show };
}
