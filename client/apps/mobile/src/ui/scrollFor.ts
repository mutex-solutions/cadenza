/** Where something is in the content, from top to bottom. */
export interface Place {
  y: number;
  height: number;
}

/** How far to scroll so that all of the part is in the frame, or its top when it is taller; 0 when nothing is hidden below. */
export function scrollFor(part: Place, frame: Place): number {
  const below = part.y + part.height - (frame.y + frame.height);
  return Math.max(0, Math.min(below, part.y - frame.y));
}

/** The same for a field you write in: where it is taller than the frame, or its top is above it, the line you write in counts. */
export function scrollForLine(part: Place, line: Place, frame: Place): number {
  const by = scrollFor(part, frame);
  const above = line.y - frame.y - by;
  return by + (above < 0 ? above : scrollFor(line, { ...frame, y: frame.y + by }));
}
