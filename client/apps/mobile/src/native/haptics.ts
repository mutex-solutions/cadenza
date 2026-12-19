import * as Haptics from "expo-haptics";

/**
 * The mock's haptics (`navigator.vibrate` on long-press, send and approve):
 * a light tap for a long-press, a success notice for a sent answer or an
 * approval. A phone without haptics simply does nothing.
 */
export const haptics = {
  press: () => void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium).catch(() => undefined),
  success: () => void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success).catch(() => undefined),
};
