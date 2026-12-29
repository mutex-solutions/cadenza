// Which words of a line are bold and which italic, with marks inside marks. The scanner in md.ts, which the look is
// drawn from, stops at the outer marks; this pairs all of them, in time proportional to the line.

export interface Marked {
  kind: "bold" | "italic";
  /** The words between the two marks, as offsets into the line. */
  from: number;
  to: number;
}

/** Marks that stand together, "***" for example. `from` to `to` are those that are not paired yet. */
interface Run {
  mark: string;
  from: number;
  to: number;
  size: number;
  opens: boolean;
  closes: boolean;
}

/** Each run can open code only up to the next run of exactly its length. */
function codeEnds(text: string): Map<number, number> {
  const last = new Map<number, number>();
  const ends = new Map<number, number>();
  for (const { 0: ticks, index } of text.matchAll(/`+/g)) {
    const previous = last.get(ticks.length);
    if (previous !== undefined) ends.set(previous, index + ticks.length);
    last.set(ticks.length, index);
  }
  return ends;
}

/** Markdown's left and right flanking rules. Stars can stand inside a word; underscores cannot. */
function runAt(text: string, from: number, to: number, caret: number): Run {
  // Treat the caret in an empty pair as a letter. Look up to two code units away for a Unicode symbol.
  const before = from === caret ? "x" : text.slice(Math.max(0, from - 2), from);
  const after = to === caret ? "x" : text.slice(to, to + 2);
  const spaceBefore = !before || /\p{White_Space}$/u.test(before);
  const spaceAfter = !after || /^\p{White_Space}/u.test(after);
  const punctBefore = /[\p{P}\p{S}]$/u.test(before);
  const punctAfter = /^[\p{P}\p{S}]/u.test(after);
  const left = !spaceAfter && (!punctAfter || spaceBefore || punctBefore);
  const right = !spaceBefore && (!punctBefore || spaceAfter || punctAfter);
  const mark = text[from] ?? "";
  return {
    mark,
    from,
    to,
    size: to - from,
    opens: left && (mark === "*" || !right || punctBefore),
    closes: right && (mark === "*" || !left || punctAfter),
  };
}

/** Markdown's rule for "*a**b*": the marks in the middle don't belong to one of the outer ones. */
const belong = (open: Run, close: Run): boolean =>
  open.mark === close.mark &&
  (!(open.closes || close.opens) || (open.size + close.size) % 3 !== 0 || (open.size % 3 === 0 && close.size % 3 === 0));

/** The bold and the italic words of a line. `caret` is a place between marks that wait for their words, or -1. */
export function markedWords(text: string, caret: number, table: boolean): Marked[] {
  const found: Marked[] = [];
  let open: Run[] = [];
  // Where a search for the start of such a mark ended without one: the next one doesn't look there again.
  const searched = new Map<string, number>();

  function close(run: Run): void {
    const key = `${run.mark}${run.size % 3}${run.opens}`;
    let bold: Run | undefined;
    while (run.from < run.to) {
      const floor = searched.get(key) ?? 0;
      let i = open.length - 1;
      let start = open[i];
      while (start && start.from >= floor && !belong(start, run)) start = open[--i];
      if (!start || start.from < floor) return void searched.set(key, run.from);
      const size = Math.min(2, start.to - start.from, run.to - run.from);
      found.push({ kind: size === 2 ? "bold" : "italic", from: start.to, to: run.from });
      start.to -= size;
      run.from += size;
      // "***a***" is bold in italic as well as italic in bold.
      if (size === 1 && start === bold && start.from === start.to && run.from === run.to) {
        found.push({ kind: "bold", from: start.from + 2, to: run.to - 2 });
      }
      bold = size === 2 ? start : undefined;
      open.length = start.from < start.to ? i + 1 : i;
    }
  }

  const ends = codeEnds(text);
  const tokens = /`+|\]\([^()\s]+\)|\\?\||\*+|_+/gu;
  for (let match = tokens.exec(text); match; match = tokens.exec(text)) {
    const { 0: token, index } = match;
    if (token[0] === "`") tokens.lastIndex = ends.get(index) ?? tokens.lastIndex;
    if (token === "|" && table) open = [];
    if (token[0] !== "*" && token[0] !== "_") continue;
    const end = index + token.length;
    const split = index < caret && caret < end;
    for (const run of split ? [runAt(text, index, caret, caret), runAt(text, caret, end, caret)] : [runAt(text, index, end, -1)]) {
      if (run.closes) close(run);
      if (run.opens && run.from < run.to) open.push(run);
    }
  }
  return found;
}
