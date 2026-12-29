import { useContext, useState } from "react";
import { Platform, useWindowDimensions, type LayoutChangeEvent } from "react-native";
import { longestWord } from "../lib/longestWord";
import { TypeContext } from "./Text";

/** Text larger than this gives way to a long word; smaller it never gets. The bars of the screens stop here too. */
const FROM = 1.55;
/** The width of a letter beside its height, with a hair to spare. */
const LETTER = 0.61;

/** Android draws lines as high as the reader's text size, also when the letters stop before it: then the font says how high. */
const FONTS_LINES = { lineHeight: undefined };

/** The room a title of this size had last, for the first drawing of the next one. */
const rooms = new Map<string, number>();

/**
 * Keeps the words of a title whole: very large text is drawn only as large as its longest word has room for. A word that
 * has none at 155 % still breaks. onLayout goes on what is as wide as the title may become, whatever the title says;
 * `less` is what stands beside the title in there. `style` goes last on the title.
 */
export function useWholeWords(title: string, size: number, less = 0) {
  const { fontScale, width: window } = useWindowDimensions();
  const { scale } = useContext(TypeContext);
  const key = `${size} ${less} ${window}`;
  const [measured, setMeasured] = useState<number>();
  if (fontScale * scale <= FROM) return {};
  const room = (measured ?? rooms.get(key) ?? window * 0.75) - less;
  const most = Math.max(FROM, room / (longestWord(title) * size * LETTER)) / scale;
  return {
    maxFontSizeMultiplier: most,
    style: Platform.OS === "android" && most < fontScale ? FONTS_LINES : undefined,
    onLayout: (e: LayoutChangeEvent) => {
      const { width } = e.nativeEvent.layout;
      // Narrower than a letter is high is no place for a title: a heading hidden for screen readers, or one not laid out.
      if (width < size) return;
      rooms.set(key, width);
      setMeasured(width);
    },
  };
}
