import { useEffect, useRef, type ComponentRef } from "react";
import { AccessibilityInfo, AppState, type HostInstance, type Text } from "react-native";

// A closed sheet makes TalkBack choose a focus of its own up to 550 ms later, and it takes Back.
const AFTER_SHEET_MS = 700;

// Whether something, such as a sheet, is in front of the app's window. Android only: an iPhone never says so.
let covered = false;
AppState.addEventListener("blur", () => {
  covered = true;
});
AppState.addEventListener("focus", () => {
  covered = false;
});

/** Moves a screen reader, when one is on, to what `at` finds by then. */
export function moveReader(at: () => HostInstance | null | false): void {
  void AccessibilityInfo.isScreenReaderEnabled().then(
    (on) => {
      const view = on && at();
      if (view) AccessibilityInfo.sendAccessibilityEvent(view, "focus");
    },
    () => undefined,
  );
}

/**
 * Puts a screen reader on a screen's title when it opens. The screens are drawn in place, so the phone doesn't notice
 * a new one, and TalkBack would start at Back without saying where the person is. A screen opened from a sheet waits
 * until the sheet is gone.
 * It moves again when `screen` changes: the title, or an id when the title can change under the reader. Empty: not yet.
 */
export function useTitleFocus(screen: string) {
  const ref = useRef<ComponentRef<typeof Text>>(null);
  useEffect(() => {
    if (!screen) return;
    let left = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const go = () => moveReader(() => !left && ref.current);
    const front = covered
      ? AppState.addEventListener("focus", () => {
          front?.remove();
          timer = setTimeout(go, AFTER_SHEET_MS);
        })
      : undefined;
    if (!front) go();
    return () => {
      left = true;
      front?.remove();
      clearTimeout(timer);
    };
  }, [screen]);
  return ref;
}
