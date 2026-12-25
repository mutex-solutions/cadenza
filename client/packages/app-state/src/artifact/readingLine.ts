/** Where in a window a reader's eyes are, in pixels from its top. */
export interface ReadingWindow {
  height: number;
  /** How far the page is scrolled, and how tall it is. */
  scrolled: number;
  page: number;
}

/** A third down, as a part of the window's height. */
const LINE = 1 / 3;

/**
 * The line you read at: a third down the window. Near the end of the page it moves down to the bottom, since the last
 * lines never scroll up to a third.
 */
export function readingLine({ height, scrolled, page }: ReadingWindow): number {
  const left = Math.max(0, page - height - scrolled);
  return Math.max(height * LINE, height - left);
}

/**
 * Sent on the document by whoever lays an artifact out anew and keeps your place itself: just before the change, and
 * again when what you read is back where it was. A post then doesn't move the page a second time.
 */
export const PLACE_EVENT = "cadenza:place";

/** Something on the page with a box, such as an element. */
interface Piece {
  getBoundingClientRect(): { top: number; height: number };
}

export interface Place {
  piece: Piece;
  /** How far down the window you read, and how far into the piece that is, from 0 to 1. */
  y: number;
  part: number;
}

/** What stands at the line: the last piece that starts above it. */
export function placeAt(pieces: readonly Piece[], line: number): Place | undefined {
  for (let i = pieces.length - 1; i >= 0; i--) {
    const piece = pieces[i] as Piece;
    const { top, height } = piece.getBoundingClientRect();
    if (height <= 0 || top > line) continue;
    const part = Math.min(1, (line - top) / height);
    return { piece, part, y: top + part * height };
  }
  return undefined;
}

/** How far a place has moved down the window since. */
export function placeMoved({ piece, part, y }: Place): number {
  const { top, height } = piece.getBoundingClientRect();
  return top + part * height - y;
}
