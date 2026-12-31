// How much of a note's page the text gets while the keyboard is up.

// Title, place, toolbar and its hairline.
const BARS = 48 + 32 + 60 + 1;

/** Three lines and the space above them (1rem) all grow with the editor's text. */
export const threeLines = (scale: number): number => (16 + 3 * 28) * scale;

/** Sideways, give the bars' space to the text if it needs it. Messages can scroll in what remains. */
export function noteRoom(at: {
  left: number;
  keyboardUp: boolean;
  sideways: boolean;
  scale: number;
  files?: number;
  attaching?: boolean;
  short?: boolean;
}): { low: boolean; spare?: number } {
  if (!at.keyboardUp || !at.sideways) return { low: false };
  // NoteFiles: padding and border, a 6 point gap between rows, Remove (44) inside two borders, and one upload line.
  const files = at.files ?? 0;
  const rows = files + Number(!!at.attaching);
  const attachments = rows ? 13 + 6 * (rows - 1) + 46 * files + (at.attaching ? 19 * at.scale : 0) : 0;
  if (!at.short && at.left >= BARS + attachments + threeLines(Math.max(1, at.scale))) return { low: false };
  return { low: true, spare: Math.max(0, at.left - threeLines(at.scale)) };
}
