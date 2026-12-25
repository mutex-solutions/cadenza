// Another version of the same note, as the smallest set of changes that turns the editor's text into it. Lines
// are compared first, then the words of the lines that differ: what nobody changed is never touched, so a caret
// in it stays where it is and undo still finds what was typed.

/** One change: the text from `from` to `to` becomes `insert`. */
export interface TextChange {
  from: number;
  to: number;
  insert: string;
  /** True for whole lines put in front of a line: a caret at `from` belongs to that line and goes after them. */
  pushes?: boolean;
}

/** Lines (or words) `a0` to `a1` of the old text become `b0` to `b1` of the new one. */
interface Hunk {
  a0: number;
  a1: number;
  b0: number;
  b1: number;
}

/** Past this many changed lines, or changed words in one stretch, the search stops and everything between the unchanged ends is one change. */
const MAX_STEPS = 1000;

/** Where each line or word was added or removed, from the shortest way found; null when it takes more than MAX_STEPS. */
function shortestEdit(a: readonly string[], b: readonly string[]): { removed: boolean[]; added: boolean[] } | null {
  const n = a.length;
  const m = b.length;
  const max = Math.min(n + m, MAX_STEPS);
  const v = new Int32Array(2 * max + 2);
  const trace: Int32Array[] = [];
  const at = (row: Int32Array, k: number): number => row[max + k] ?? 0;
  const goesDown = (row: Int32Array, k: number, d: number): boolean => k === -d || (k !== d && at(row, k - 1) < at(row, k + 1));
  for (let d = 0; d <= max; d++) {
    trace.push(v.slice());
    for (let k = -d; k <= d; k += 2) {
      let x = goesDown(v, k, d) ? at(v, k + 1) : at(v, k - 1) + 1;
      while (x < n && x - k < m && a[x] === b[x - k]) x++;
      v[max + k] = x;
      if (x >= n && x - k >= m) return walkBack(trace, d, n, m, goesDown, at);
    }
  }
  return null;
}

function walkBack(
  trace: readonly Int32Array[],
  steps: number,
  n: number,
  m: number,
  goesDown: (row: Int32Array, k: number, d: number) => boolean,
  at: (row: Int32Array, k: number) => number,
): { removed: boolean[]; added: boolean[] } {
  const removed = new Array<boolean>(n).fill(false);
  const added = new Array<boolean>(m).fill(false);
  let x = n;
  let y = m;
  for (let d = steps; d > 0; d--) {
    const row = trace[d];
    if (!row) break;
    const k = x - y;
    const down = goesDown(row, k, d);
    const fromK = down ? k + 1 : k - 1;
    x = at(row, fromK);
    y = x - fromK;
    if (down) added[y] = true;
    else removed[x] = true;
  }
  return { removed, added };
}

/** The runs of lines or words that differ, in order. */
function hunksOf(a: readonly string[], b: readonly string[]): Hunk[] {
  if (a.length === 0 && b.length === 0) return [];
  const whole = [{ a0: 0, a1: a.length, b0: 0, b1: b.length }];
  if (a.length === 0 || b.length === 0) return whole;
  const edit = shortestEdit(a, b);
  if (!edit) return whole;
  const out: Hunk[] = [];
  for (let i = 0, j = 0; i < a.length || j < b.length;) {
    if (!edit.removed[i] && !edit.added[j]) {
      i++;
      j++;
      continue;
    }
    const hunk = { a0: i, a1: i, b0: j, b1: j };
    while (edit.removed[i] || edit.added[j]) {
      if (edit.removed[i]) i++;
      else j++;
    }
    out.push({ ...hunk, a1: i, b1: j });
  }
  return out;
}

/** Words, and each space, sign and line end by itself. Scripts written without spaces go character by character. */
const WORDS =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}]|(?:(?![\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}])[\p{L}\p{M}\p{N}_])+|[^]/gu;

const HIGH_SURROGATE = /[\ud800-\udbff]$/;
const LOW_SURROGATE = /^[\udc00-\udfff]/;

/** A changed stretch without the characters both sides share at its ends; never cut inside one character. */
function trimmed(text: string, from: number, to: number, insert: string): TextChange {
  const old = text.slice(from, to);
  let head = 0;
  while (head < old.length && head < insert.length && old[head] === insert[head]) head++;
  if (HIGH_SURROGATE.test(old.slice(0, head))) head--;
  let tail = 0;
  while (tail < old.length - head && tail < insert.length - head && old[old.length - 1 - tail] === insert[insert.length - 1 - tail]) tail++;
  if (tail > 0 && LOW_SURROGATE.test(old.slice(old.length - tail))) tail--;
  return { from: from + head, to: to - tail, insert: insert.slice(head, insert.length - tail) };
}

/** A changed stretch as the changes to its words, so the words between two of them stay untouched. */
function wordChanges(text: string, from: number, to: number, insert: string): TextChange[] {
  const a = text.slice(from, to).match(WORDS) ?? [];
  const b = insert.match(WORDS) ?? [];
  const out: TextChange[] = [];
  let pos = from;
  let read = 0;
  for (const { a0, a1, b0, b1 } of hunksOf(a, b)) {
    for (; read < a0; read++) pos += a[read]?.length ?? 0;
    const start = pos;
    for (; read < a1; read++) pos += a[read]?.length ?? 0;
    out.push(trimmed(text, start, pos, b.slice(b0, b1).join("")));
  }
  return out;
}

/** The changes that turn `text` into `next`, in order and apart from each other. Lines end at "\n" only. */
export function changesBetween(text: string, next: string): TextChange[] {
  if (text === next) return [];
  const a = text.split("\n");
  const b = next.split("\n");
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;
  const starts: number[] = [0];
  for (const line of a) starts.push((starts[starts.length - 1] ?? 0) + line.length + 1);
  const start = (line: number): number => starts[line] ?? 0;
  const hunks = hunksOf(a.slice(head, a.length - tail), b.slice(head, b.length - tail));
  return hunks.flatMap(({ a0, a1, b0, b1 }) => {
    const lines = b.slice(head + b0, head + b1).join("\n");
    const first = head + a0;
    const last = head + a1;
    if (b0 === b1)
      return last < a.length
        ? { from: start(first), to: start(last), insert: "" }
        : { from: start(first) - 1, to: text.length, insert: "" };
    if (a0 === a1) {
      return first < a.length
        ? { from: start(first), to: start(first), insert: `${lines}\n`, pushes: true }
        : { from: text.length, to: text.length, insert: `\n${lines}` };
    }
    return wordChanges(text, start(first), start(last) - 1, lines);
  });
}
