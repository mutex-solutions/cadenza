import { useEffect, useState } from "react";
import { Keyboard, Platform } from "react-native";

/**
 * How tall the on-screen keyboard is, 0 when it's down. A bottom sheet sits
 * above it by this much: a Modal doesn't resize for the keyboard (QA F4).
 * iOS says before the keyboard moves, Android only after.
 */
export function useKeyboardHeight(): number {
  const [height, setHeight] = useState(0);
  useEffect(() => {
    const ios = Platform.OS === "ios";
    const show = Keyboard.addListener(ios ? "keyboardWillShow" : "keyboardDidShow", (e) => setHeight(e.endCoordinates.height));
    const hide = Keyboard.addListener(ios ? "keyboardWillHide" : "keyboardDidHide", () => setHeight(0));
    return () => {
      show.remove();
      hide.remove();
    };
  }, []);
  return height;
}
