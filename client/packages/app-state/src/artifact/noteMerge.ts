// Merging a note by line, on the web and the phone: what I wrote, what the server has now, and the text both started
// from. Lines only the other side changed come in; where both changed the same lines, mine stay. Theirs stay too,
// under mine, when no version of the note holds them.
import type { FileRef } from "@cadenza/app-transport/api";
import { attachedFile } from "./attached.ts";
import type { DraftText } from "./draftTexts.ts";
import { filePlaced, nameAdditions } from "./noteFiles.ts";

/** @internal Exported for its tests. */
export interface LineMerge {
  /** The text to go on with: mine, plus the lines only they changed. */
  text: string;
  /** Places where both changed the same lines differently. Mine stayed there. */
  clashes: number;
}

export interface NoteMerge {
  text: DraftText;
  clashes: number;
  /** All that clashed is what I took out and they changed: it is back. */
  back?: boolean;
  /** The files of the base that clashed, when nothing else did. */
  met?: string[];
}

/** Above this many pairs of lines to compare, the middle of two texts counts as one changed place. */
export const MAX_PAIRS = 4_000_000;

/** Lines `from` to `to` of the base became `lines`. */
interface Change {
  from: number;
  to: number;
  lines: number[];
}

/** Gives each different line a number, kept in texts, and a text as the numbers of its lines. */
export function numbering(texts: string[]): (text: string) => number[] {
  const words = new Map<string, number>();
  return (text) =>
    text.split("\n").map((line) => {
      let n = words.get(line);
      if (n === undefined) {
        n = texts.length;
        words.set(line, n);
        texts.push(line);
      }
      return n;
    });
}

/**
 * base is the last text the server confirmed to this editor, mine the editor's, theirs the text now. With keepBoth,
 * their lines of a clash that mine don't have follow mine. arrived is an earlier text of mine that theirs was made
 * from. @internal Exported for its tests.
 */
export function mergeLines(base: string, mine: string, theirs: string, keepBoth = false, arrived = base, pics: FileRef[] = []): LineMerge {
  if (mine === theirs || theirs === base) return { text: mine, clashes: 0 };
  if (mine === base) return { text: theirs, clashes: 0 };
  const texts: string[] = [];
  const numbered = numbering(texts);
  const b = numbered(base);
  const myLines = numbered(mine);
  const [m, t] = addedOnce(changes(b, myLines), changes(b, numbered(theirs)), changes(b, numbered(arrived)), b);
  const out: number[] = [];
  let clashes = 0;
  let at = 0;
  let i = 0;
  let j = 0;
  while (i < m.length || j < t.length) {
    // The next change of either side, and every change of the other side that shares lines with it. Changes that only
    // touch are separate: a line they added after the line I am writing comes in.
    const first = Math.min(m[i]?.from ?? Infinity, t[j]?.from ?? Infinity);
    const added = (c: Change | undefined) => !!c && c.from === first && c.to === first;
    const mineHere: Change[] = [];
    const theirsHere: Change[] = [];
    let end = first;
    if (added(m[i]) || added(t[j])) {
      // Lines added at one place, by one side or by both.
      const mc = m[i];
      const tc = t[j];
      if (mc && added(mc)) {
        mineHere.push(mc);
        i++;
      }
      if (tc && added(tc)) {
        theirsHere.push(tc);
        j++;
      }
    } else {
      for (let grew = true; grew;) {
        grew = false;
        const mc = m[i];
        if (mc && (mc.from < end || mc.from === first)) {
          mineHere.push(mc);
          end = Math.max(end, mc.to);
          i++;
          grew = true;
        }
        const tc = t[j];
        if (tc && (tc.from < end || tc.from === first)) {
          theirsHere.push(tc);
          end = Math.max(end, tc.to);
          j++;
          grew = true;
        }
      }
    }
    add(out, b, at, first);
    const mineLines = side(b, first, end, mineHere);
    const theirLines = side(b, first, end, theirsHere);
    if (!mineHere.length) add(out, theirLines);
    // Both added lines here and no line of either was changed: both stay.
    else if (theirsHere.length && end === first)
      add(
        out,
        bothAdded(mineLines, theirLines, (n = -1) => !texts[n]?.trim()),
      );
    else {
      add(out, mineLines);
      if (theirsHere.length && !sameLines(mineLines, theirLines)) {
        clashes++;
        addTheirs(out, mineLines, theirLines, keepBoth);
      }
    }
    at = end;
  }
  add(out, b, at);
  if (clashes && !keepBoth) putBack(out, myLines, texts, pics);
  return { text: out.map((n) => texts[n]).join("\n"), clashes };
}

/**
 * Their lines of a clash, after mine. With keepTheirs, those mine don't have there stay. Without, they are marked with
 * negative numbers: a retry can move one of my lines into this clash, and its old place may go elsewhere in the merge.
 */
function addTheirs(out: number[], mineLines: number[], theirLines: number[], keepTheirs: boolean): void {
  for (const n of theirLines) {
    if (!keepTheirs) out.push(-1 - n);
    else if (!mineLines.includes(n)) out.push(n);
  }
}

/** Keep my missing lines and their new pictures: a picture next to a changed line can land in the same clash. */
function putBack(out: number[], mine: number[], texts: string[], addedPics: FileRef[]): void {
  const missing = new Set(mine);
  if (addedPics.length)
    texts.forEach((line, n) => {
      const dest = /^!\[[^\]]*\]\((.+)\)$/.exec(line.trim())?.[1];
      if (dest && attachedFile(addedPics, dest)) missing.add(n);
    });
  for (const n of out) missing.delete(n);
  let write = 0;
  for (const n of out) {
    if (n >= 0) out[write++] = n;
    else if (missing.delete(-1 - n) && texts[-1 - n]?.trim()) out[write++] = -1 - n;
  }
  out.length = write;
}

/**
 * The same for a whole note: the title as one value, the text by line, the files by name. keepTheirs is for a text
 * of theirs that is in no version: nothing else would hold the lines mine replace, so they stay, a title as a line.
 * arrived: the body of a save of mine that got no answer, when a version shows that it arrived. own: the files of such
 * saves; theirs with one of them did not change it. A file one side changed and the other took out stays, in its place.
 */
export function mergeNote(
  base: DraftText,
  mine: DraftText,
  theirs: DraftText,
  keepTheirs = false,
  arrived?: string,
  own: FileRef[] = [],
): NoteMerge {
  // What is changed here wins, so nothing of theirs comes back in its place: that is told as a file both changed.
  const outHere = takenOut(base, mine, theirs, own).filter((name) => !changedIn(base.files, mine.files, name));
  const outThere = takenOut(base, theirs, mine);
  const local = nameAdditions(base, withPlaces(base, mine, outHere), theirs);
  const added = theirs.files.filter((f) => !base.files.some((b) => b.name === f.name));
  const body = mergeLines(base.body, local.body, withPlaces(base, theirs, outThere).body, keepTheirs, arrived, added);
  const changed = mine.title.normalize() !== base.title.normalize();
  const titleClash = changed && theirs.title.normalize() !== base.title.normalize() && mine.title.normalize() !== theirs.title.normalize();
  const theirTitle = keepTheirs && titleClash && theirs.title ? `${theirs.title}\n` : "";
  const inBoth = mine.files.filter((f) => bothChanged(base.files, [f], theirs.files, own)).map((f) => f.name);
  const lines = body.clashes + (titleClash ? 1 : 0);
  const other = lines + inBoth.length + outThere.length;
  const met = [...inBoth, ...outThere, ...outHere];
  return {
    text: {
      title: changed ? mine.title : theirs.title,
      body: theirTitle + body.text,
      files: mergeFiles(base.files, local.files, theirs.files),
    },
    clashes: other + outHere.length,
    ...(!other && outHere.length && { back: true }),
    ...(!lines && met.length && { met }),
  };
}

/** Whether the file of this name is there with other bytes than in the base. */
const changedIn = (base: FileRef[], files: FileRef[], name: string): boolean =>
  files.some((f) => f.name === name && !base.some((b) => b.name === name && b.sha256 === f.sha256));

/** The files of the base that `side` took out of its text, or out of its list, and `other` has with other bytes. */
function takenOut(base: DraftText, side: DraftText, other: DraftText, own: FileRef[] = []): string[] {
  const out = base.files.filter(({ name }) => {
    const there = other.files.find((f) => f.name === name);
    if (!there || !changedIn(base.files, other.files, name)) return false;
    if (own.some((f) => f.name === name && f.sha256 === there.sha256)) return false;
    const placed = (t: DraftText) => filePlaced(name, t.files, t.body);
    if (placed(base) && !placed(other)) return false;
    return !side.files.some((f) => f.name === name) || (placed(base) && !placed(side));
  });
  return out.map((f) => f.name);
}

/** side with the lines of the base that name these files, where they were. What else it changed there stays changed. */
function withPlaces(base: DraftText, side: DraftText, names: string[]): DraftText {
  if (!names.length) return side;
  const texts: string[] = [""];
  const numbered = numbering(texts);
  const b = numbered(base.body);
  const empty = (n = 0) => !texts[n]?.trim();
  const placing = (n: number) => names.some((name) => filePlaced(name, base.files, texts[n] ?? ""));
  const out: number[] = [];
  let at = 0;
  for (const { from, to, lines } of changes(b, numbered(side.body))) {
    add(out, b, at, from);
    at = to;
    const gone = b.slice(from, to);
    const back = gone.filter(placing);
    // Only their paragraphs were deleted: all is as it was.
    if (back.length && !lines.length && gone.every((n) => empty(n) || back.includes(n))) {
      add(out, gone);
      continue;
    }
    add(out, lines);
    for (const n of back) {
      if (!empty(out.at(-1))) out.push(0);
      out.push(n);
    }
    if (back.length && !empty(b[to])) out.push(0);
  }
  add(out, b, at);
  return { ...side, body: out.map((n) => texts[n]).join("\n") };
}

/** Whether a file of the base has other bytes in both, and not the same. Under its name there is room for only one. */
export function bothChanged(base: FileRef[], mine: FileRef[], theirs: FileRef[], own: FileRef[] = []): boolean {
  const hash = (files: FileRef[], name: string) => files.find((f) => f.name === name)?.sha256;
  return mine.some(({ name, sha256 }) => {
    const was = hash(base, name);
    const other = hash(theirs, name);
    if (!was || !other || was === sha256 || was === other || sha256 === other) return false;
    return !own.some((f) => f.name === name && f.sha256 === other);
  });
}

function mergeFiles(base: FileRef[], mine: FileRef[], theirs: FileRef[]): FileRef[] {
  const byName = (files: FileRef[]) => new Map(files.map((f) => [f.name, f]));
  const was = byName(base);
  const their = byName(theirs);
  const my = byName(mine);
  const out: FileRef[] = [];
  for (const f of mine) {
    const before = was.get(f.name);
    const other = their.get(f.name);
    const untouched = before?.sha256 === f.sha256;
    // They removed a file I left alone: it goes. They changed one I left alone: theirs.
    if (untouched && !other) continue;
    out.push(untouched && other ? other : f);
  }
  for (const f of theirs) {
    if (my.has(f.name)) continue;
    // I removed it: it stays removed, unless they changed it since.
    if (was.get(f.name)?.sha256 !== f.sha256) out.push(f);
  }
  return out;
}

const cell = (table: Uint16Array, at: number): number => table[at] ?? 0;

/** Appends lines[from..to) one by one: a long text is more than a call can take as arguments. */
function add(out: number[], lines: number[], from = 0, to = lines.length): void {
  for (let k = from; k < to; k++) {
    const line = lines[k];
    if (line !== undefined) out.push(line);
  }
}

function sameLines(a: number[], b: number[]): boolean {
  return a.length === b.length && a.every((n, k) => n === b[k]);
}

/**
 * Lines two sides added at one place, mine first. What both begin or end with is there once: mostly lines of mine that
 * the other side has from a save without an answer. Empty lines next to it stay with each side, as its paragraphs.
 */
function bothAdded(mine: number[], theirs: number[], empty: (n?: number) => boolean): number[] {
  const most = Math.min(mine.length, theirs.length);
  let start = 0;
  while (start < most && mine[start] === theirs[start]) start++;
  let end = 0;
  while (end < most - start && mine[mine.length - 1 - end] === theirs[theirs.length - 1 - end]) end++;
  if (start + end === theirs.length) return mine;
  if (start + end === mine.length) return theirs;
  while (start && empty(mine[start - 1])) start--;
  while (end && empty(mine[mine.length - end])) end--;
  return [...mine.slice(0, mine.length - end), ...theirs.slice(start)];
}

/**
 * Both sides' changes, with the lines of a save that arrived only on one of them, where the other also changed the line
 * right before or after: these are the same lines, not a second time the same. Not a line that save also took out
 * elsewhere, a moved one: which of the two the other side's line stands for is not known, so both stay.
 */
function addedOnce(mine: Change[], theirs: Change[], arrived: Change[], base: number[]): [Change[], Change[]] {
  const moved = new Set(arrived.flatMap((c) => base.slice(c.from, c.to)));
  const added = new Map(arrived.filter((c) => c.from === c.to && !c.lines.some((n) => moved.has(n))).map((c) => [c.from, c.lines]));
  if (!added.size) return [mine, theirs];
  const without = (side: Change[], other: Change[]) => {
    const changed = other.filter((c) => c.to > c.from);
    const from = new Map(changed.map((c) => [c.from, c]));
    const to = new Map(changed.map((c) => [c.to, c]));
    return side.filter(({ from: at, to: end, lines }, k) => {
      if (end > at || !sameLines(lines, added.get(at) ?? [])) return true;
      // The other side's lines there must all come in: where they clash with one more change, the added ones stay.
      const after = from.get(at);
      if (after && (side[k + 1]?.from ?? Infinity) >= after.to && sameLines(lines, after.lines.slice(0, lines.length))) return false;
      const before = to.get(at);
      return !(before && (side[k - 1]?.to ?? 0) <= before.from && sameLines(lines, before.lines.slice(-lines.length)));
    });
  };
  return [without(mine, theirs), without(theirs, mine)];
}

/** What one side made of the base's lines from..to, given its changes inside them. */
function side(base: number[], from: number, to: number, changed: Change[]): number[] {
  const out: number[] = [];
  let at = from;
  for (const c of changed) {
    add(out, base, at, c.from);
    add(out, c.lines);
    at = c.to;
  }
  add(out, base, at, to);
  return out;
}

/** The changes that turn a into b, in order, with an unchanged line between any two. */
export function changes(a: number[], b: number[]): Change[] {
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let endA = a.length;
  let endB = b.length;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--;
    endB--;
  }
  const n = endA - start;
  const m = endB - start;
  if (!n && !m) return [];
  if (!n || !m || n * m > MAX_PAIRS) return [{ from: start, to: endA, lines: b.slice(start, endB) }];
  // The longest run of lines both have in the same order; n * m is small enough that neither side passes 65,535 lines
  // in common.
  const width = m + 1;
  const table = new Uint16Array((n + 1) * width);
  for (let x = n - 1; x >= 0; x--) {
    for (let y = m - 1; y >= 0; y--) {
      table[x * width + y] =
        a[start + x] === b[start + y]
          ? cell(table, (x + 1) * width + y + 1) + 1
          : Math.max(cell(table, (x + 1) * width + y), cell(table, x * width + y + 1));
    }
  }
  const out: Change[] = [];
  let x = 0;
  let y = 0;
  let open: Change | undefined;
  while (x < n || y < m) {
    if (x < n && y < m && a[start + x] === b[start + y]) {
      open = undefined;
      x++;
      y++;
      continue;
    }
    if (!open) {
      open = { from: start + x, to: start + x, lines: [] };
      out.push(open);
    }
    if (y < m && (x === n || cell(table, x * width + y + 1) >= cell(table, (x + 1) * width + y))) {
      add(open.lines, b, start + y, start + y + 1);
      y++;
    } else open.to = start + ++x;
  }
  return out;
}
