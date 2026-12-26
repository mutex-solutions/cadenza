const LINES = 40;

/** A long text in pieces of a few lines, so that a list draws only what is on the screen. Joined by line ends they are the text. */
export function textPieces(text: string): string[] {
  const lines = text.split("\n");
  const pieces: string[] = [];
  for (let at = 0; at < lines.length; at += LINES) pieces.push(lines.slice(at, at + LINES).join("\n"));
  return pieces;
}
