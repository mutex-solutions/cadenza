// How much of a note's page the text gets while the keyboard is up.

// Title, place, toolbar and its hairline.
const BARS = 48 + 32 + 60 + 1;

/** Three lines and the space above them (1rem) all grow with the editor's text. */
export const threeLines = (scale: number): number => (16 + 3 * 28) * scale;

/**
 * Where three lines don't fit beside everything else, the text goes first. Sideways the bars give way to it, and messages
 * can scroll in what remains. Held upright only the list of files does: it becomes one line.
 */
export function noteRoom(at: {
  left: number;
  keyboardUp: boolean;
  sideways: boolean;
  scale: number;
  files?: number;
  attaching?: boolean;
  short?: boolean;
}): { low: boolean; spare?: number; oneLine?: boolean } {
  if (!at.keyboardUp) return { low: false };
  // NoteFiles: padding and border, a 6 point gap between rows, Remove (44) inside two borders, and one upload line.
  const files = at.files ?? 0;
  const rows = files + Number(!!at.attaching);
  const attachments = rows ? 13 + 6 * (rows - 1) + 46 * files + (at.attaching ? 19 * at.scale : 0) : 0;
  const enough = !at.short && at.left >= BARS + attachments + threeLines(Math.max(1, at.scale));
  // An upload without a file beside it takes less than the one line would.
  if (!at.sideways) return !enough && files ? { low: false, oneLine: true } : { low: false };
  if (enough) return { low: false };
  return { low: true, spare: Math.max(0, at.left - threeLines(at.scale)) };
}
