// The stars right before and after a place: they say whether bold or italic marks stand around it.

export function starsBefore(text: string, at: number): number {
  let from = at;
  while (text[from - 1] === "*") from--;
  return at - from;
}

export function starsAfter(text: string, at: number): number {
  let to = at;
  while (text[to] === "*") to++;
  return to - at;
}

/** Whether that many stars on both sides hold the mark. Three stars are both marks, so one star may be half of a "**". */
export function holdsMark(before: number, after: number, mark: "**" | "*"): boolean {
  const has = (stars: number): boolean => (mark === "**" ? stars >= 2 : stars % 2 === 1);
  return has(before) && has(after);
}
