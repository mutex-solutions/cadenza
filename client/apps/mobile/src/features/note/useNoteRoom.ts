import { useMemo, useState } from "react";
import { Platform, useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { noteRoom, threeLines } from "../../lib/notes/room";
import { useKeyboardCover } from "../../ui/useKeyboardHeight";
import { useTextScale } from "../../ui/useLargeText";

/**
 * Whether a low page is for the text first: the bars or the list of files give way to it, and the page brings the
 * caret's row back after a turn. On Android. iPhone and iPad keep their bars and leave the scrolling to the system.
 * Only this decides it.
 */
export const textFirst = (): boolean => Platform.OS === "android";

/** Whether the keyboard is up, and what gives way where it leaves little: all but the text, or the list of files (`oneLine`). */
export function useNoteRoom(
  files: number,
  attaching: boolean,
): { keyboardUp: boolean; low: boolean; spare?: number; oneLine?: boolean; measure?: (height: number) => void } {
  const { width, height } = useWindowDimensions();
  const { top, bottom } = useSafeAreaInsets();
  const cover = useKeyboardCover();
  const scale = useTextScale();
  const keyboardUp = cover > 0;
  const sideways = width > height;
  const left = height - top - bottom - cover;
  // A wrapped bar or a message can take more than the usual rows. Don't measure again with the bars gone:
  // the editor growing back would bring them straight back too.
  const layout = useMemo(
    () => ({ width, left, keyboardUp, sideways, scale, files, attaching }),
    [width, left, keyboardUp, sideways, scale, files, attaching],
  );
  const [shortAt, setShortAt] = useState<typeof layout>();
  if (!textFirst()) return { keyboardUp, low: false };
  const room = noteRoom({ ...layout, short: shortAt === layout });
  if (!keyboardUp || room.low || room.oneLine || (!sideways && !files)) return { keyboardUp, ...room };
  const measure = (height: number) => {
    if (height < threeLines(scale)) setShortAt(layout);
  };
  return { keyboardUp, ...room, measure };
}
