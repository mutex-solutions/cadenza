import type { AccessibilityActionEvent } from "react-native";
import { haptics } from "../native/haptics";

/** What a Pressable needs so that holding it opens its menu, for a finger and for a screen reader. Every row holds the same way. */
export const onHold = (menu: () => void) => ({
  accessibilityHint: "Long-press for more",
  accessibilityActions: [{ name: "longpress", label: "More" }],
  onAccessibilityAction: (e: AccessibilityActionEvent) => {
    if (e.nativeEvent.actionName === "longpress") menu();
  },
  onLongPress: () => {
    haptics.press();
    menu();
  },
  delayLongPress: 380,
});
