import { Platform, type AccessibilityRole } from "react-native";

/**
 * The kind a screen reader says after a control's name. iOS has no word for a menu's row or a tab and says nothing: there
 * both are buttons, and a chosen tab is a selected one.
 */
export const readRole = (role: AccessibilityRole): AccessibilityRole =>
  Platform.OS === "ios" && (role === "menuitem" || role === "tab") ? "button" : role;
