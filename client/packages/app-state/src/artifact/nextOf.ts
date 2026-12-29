/**
 * Finds the next place in text that a pattern (with the g flag) fits, asked from places that only go forward. What it
 * found is kept until it is passed, so a long text with no end to find is read once and not again from every start.
 */
export function nextOf(text: string, pattern: RegExp): (from: number) => number {
  let at = -1;
  return (from) => {
    if (at < from) {
      pattern.lastIndex = from;
      at = pattern.exec(text)?.index ?? text.length;
    }
    return at;
  };
}
