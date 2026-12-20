import * as Haptics from "expo-haptics";

/** A tap for a long-press and a success notice for a sent answer or approval; a phone without haptics does nothing. */
export const haptics = {
  press: () => void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium).catch(() => undefined),
  success: () => void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success).catch(() => undefined),
};
