// Which changes in a save without an answer are still here, but gone from the merged note.
import { changes, MAX_PAIRS, numbering } from "./noteMerge.ts";

interface Removed {
  line: number;
  index: number;
  gap: number;
  moved?: boolean;
}

/** Index each saved line in the other text. Match unchanged runs first, then moves among the leftovers. */
function align(other: number[], saved: number[]) {
  const at: (number | undefined)[] = new Array(saved.length);
  const changed: number[] = [];
  const removed: Removed[] = [];
  const copies = new Map<number, Removed[]>();
  let i = 0;
  let j = 0;
  for (const { from, to, lines } of changes(other, saved)) {
    while (i < from) at[j++] = i++;
    while (i < to) {
      const line = other[i] ?? -1;
      const item = { line, index: i++, gap: j };
      removed.push(item);
      const group = copies.get(line);
      if (group) group.push(item);
      else copies.set(line, [item]);
    }
    for (let n = 0; n < lines.length; n++) changed.push(j++);
  }
  while (i < other.length) at[j++] = i++;
  for (let k = changed.length - 1; k >= 0; k--) {
    const pos = changed[k] ?? -1;
    const match = copies.get(saved[pos] ?? -1)?.pop();
    if (match) {
      match.moved = true;
      at[pos] = match.index;
    }
  }
  return { at, changed, removed, text: other };
}

type Alignment = ReturnType<typeof align>;

/** For each gap in the saved text, find the closest base lines still in both texts. */
function anchors(before: Alignment, local: Alignment, merged: Alignment) {
  const common = (i: number) => before.at[i] !== undefined && local.at[i] !== undefined && merged.at[i] !== undefined;
  const left = [-1];
  const right: number[] = [];
  const n = before.at.length;
  right[n] = n;
  for (let i = 0; i < n; i++) {
    left[i + 1] = common(i) ? i : (left[i] ?? -1);
    const j = n - i - 1;
    right[j] = common(j) ? j : (right[j + 1] ?? n);
  }
  return { left: (gap: number) => left[gap] ?? -1, right: (gap: number) => right[gap] ?? n };
}

type Anchors = ReturnType<typeof anchors>;

/** How often each line is in a text. */
function counts(text: number[]): Map<number, number> {
  const out = new Map<number, number>();
  for (const line of text) out.set(line, (out.get(line) ?? 0) + 1);
  return out;
}

/**
 * A removed line can be back even if an equal line disappeared elsewhere: count inside its gap. A line with words that
 * the note has more often than I do is back too, wherever it is. Empty lines are too common to tell that way.
 */
function restored(before: Alignment, local: Alignment, merged: Alignment, edges: Anchors, texts: string[]): boolean {
  if (!before.removed.length) return false;
  const mine = counts(local.text);
  const theirs = counts(merged.text);
  let budget = MAX_PAIRS;
  for (const { moved, line, gap } of before.removed) {
    const back = theirs.get(line) ?? 0;
    if (moved || !back) continue;
    if (texts[line]?.trim() && back > (mine.get(line) ?? 0)) return true;
    const copies = ({ text, at }: Alignment) => {
      const start = (at[edges.left(gap)] ?? -1) + 1;
      const end = at[edges.right(gap)] ?? text.length;
      // When the boundaries trade places the old gap is ambiguous.
      if (start > end || (budget -= end - start) < 0) return undefined;
      let count = 0;
      for (let i = start; i < end; i++) if (text[i] === line) count++;
      return count;
    };
    const here = copies(local);
    const there = copies(merged);
    if (here === undefined || there === undefined || there > here) return true;
  }
  return false;
}

/** A move changes the order with every line it crossed, not just its new neighbour. */
function reversed(i: number, j: number, local: Alignment, merged: Alignment): boolean {
  const a = local.at[i];
  const b = local.at[j];
  const x = merged.at[i];
  const y = merged.at[j];
  return a !== undefined && b !== undefined && x !== undefined && y !== undefined && a < b && x > y;
}

/** An inserted run belongs between its anchors. Either neighbour can move away on its own. */
function displaced(i: number, local: Alignment, merged: Alignment, edges: Anchors): boolean {
  const left = edges.left(i);
  const right = edges.right(i + 1);
  if (!reversed(left, right, local, merged)) return reversed(left, i, local, merged) || reversed(i, right, local, merged);
  // The neighbours traded places. The insertion can stay with either, but not cross both or leave the section.
  return (
    (reversed(left, i, local, merged) && reversed(i, right, local, merged)) ||
    reversed(edges.left(left), i, local, merged) ||
    reversed(i, edges.right(right + 1), local, merged)
  );
}

export function lostLines(base: string, arrived: string, mine: string, after: string): boolean {
  const texts: string[] = [];
  const lines = numbering(texts);
  const saved = lines(arrived.normalize());
  const before = align(lines(base.normalize()), saved);
  const local = align(lines(mine.normalize()), saved);
  const merged = align(lines(after.normalize()), saved);
  const edges = anchors(before, local, merged);
  if (restored(before, local, merged, edges, texts)) return true;
  let budget = MAX_PAIRS;
  let previous = -1;
  for (const i of before.changed) {
    if (local.at[i] === undefined) continue;
    if (merged.at[i] === undefined || reversed(previous, i, local, merged)) return true;
    previous = i;
    const start = before.at[i];
    if (start === undefined) {
      if (displaced(i, local, merged, edges)) return true;
      continue;
    }
    // As in the merge, bound the work on large rewrites. If unsure, offer the saved version.
    if ((budget -= saved.length) < 0) return true;
    for (let j = 0; j < saved.length; j++) {
      const other = before.at[j];
      if (other === undefined) continue;
      if (i < j && start > other && reversed(i, j, local, merged)) return true;
      if (j < i && other > start && reversed(j, i, local, merged)) return true;
    }
  }
  return false;
}
