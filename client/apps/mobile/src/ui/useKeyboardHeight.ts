import { useEffect, useState } from "react";
import { Keyboard, Platform } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

/**
 * How tall the system says the on-screen keyboard is, 0 when it's down.
 * What appears while the keyboard is up already starts with its height.
 * iOS says before the keyboard moves, Android only after.
 */
function useKeyboardHeight(): number {
  const [height, setHeight] = useState(() => Keyboard.metrics()?.height ?? 0);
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

/**
 * From the end of the screen to the top of the keyboard, 0 when it's down. A bottom sheet sits above it by this much:
 * a Modal doesn't resize for the keyboard, and it reaches behind the bar at the bottom, which Android leaves out.
 */
export function useKeyboardTop(): number {
  const height = useKeyboardHeight();
  const { bottom } = useSafeAreaInsets();
  return height && Platform.OS !== "ios" ? height + bottom : height;
}

/** How much of the app's safe area the keyboard covers. iOS counts the bar at the bottom in the keyboard's height, Android doesn't. */
export function useKeyboardCover(): number {
  const height = useKeyboardHeight();
  const { bottom } = useSafeAreaInsets();
  return Platform.OS === "ios" ? Math.max(0, height - bottom) : height;
}
