/** Where something is in the content, from top to bottom. */
interface Place {
  y: number;
  height: number;
}

/** How far to scroll so that all of the part is in the frame, or its top when it is taller; 0 when nothing is hidden below. */
export function scrollFor(part: Place, frame: Place): number {
  const below = part.y + part.height - (frame.y + frame.height);
  return Math.max(0, Math.min(below, part.y - frame.y));
}
