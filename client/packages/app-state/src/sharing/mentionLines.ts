/** Reads the lines of raw Markdown as the server's reader does: which are code, by the quotes and list items around them. */

/** A quote or a list item. */
interface Around {
  quote?: boolean;
  started?: boolean;
  /** How far in the text of an item is. */
  indent: number;
  /** An item with nothing yet: a blank line ends it. */
  empty: boolean;
  /** The - or . of an item: another one begins another list. */
  mark: string;
}

/** More quotes and items inside each other than this are not followed: no names from there on, as on the server. */
const most = 100;
// Right before a Windows line end the page takes the mark for a word.
const itemMark = /^(?:[-+*]|\d{1,9}[.)])(?=[ \t]|$)/;
const rule = /^(?:(?:\*[ \t\r]*){3,}|(?:-[ \t\r]*){3,}|(?:_[ \t\r]*){3,})$/;
const heading = /^#{1,6}(?:[ \t\r]|$)/;
const underline = /^(?:=+|-+)[ \t\r]*$/;
const fenceMark = /^(?:`{3,}(?=[^`]*$)|~{3,})/;

/** A line read from the left. A tab fills up to the next column of four and can be taken in parts. */
class Line {
  private at = 0;
  private col = 0;
  /** Columns left of a tab that is read. */
  private pad = 0;
  private readonly text: string;
  constructor(text: string) {
    this.text = text;
  }

  /** What is left, without the space before it. */
  words() {
    return this.text.slice(this.at).replace(/^[ \t]+/, "");
  }
  blank() {
    return /^[ \t\r]*$/.test(this.text.slice(this.at));
  }
  /** How many columns of space come next. */
  indent() {
    let n = this.pad;
    for (let i = this.at; i < this.text.length; i++) {
      if (this.text[i] === " ") n++;
      else if (this.text[i] === "\t") n += 4 - ((this.col + n - this.pad) % 4);
      else break;
    }
    return n;
  }
  /** Takes up to cols columns of space. */
  skip(cols: number) {
    while (cols > 0) {
      const next = this.text[this.at];
      if (!this.pad && next !== " " && next !== "\t") return;
      if (!this.pad) {
        this.pad = next === "\t" ? 4 - (this.col % 4) : 1;
        this.col += this.pad;
        this.at++;
      }
      const took = Math.min(cols, this.pad);
      this.pad -= took;
      cols -= took;
    }
  }
  /** Takes the mark of a quote and the space after it. */
  quote() {
    if (this.indent() >= 4 || !this.words().startsWith(">")) return false;
    this.skip(this.indent());
    this.step(1);
    this.skip(1);
    return true;
  }
  /** The mark of the list item that begins here. The page takes none behind a whole tab. */
  itemMark() {
    return /^ *\t/.test(this.text.slice(this.at)) ? undefined : itemMark.exec(this.words())?.[0];
  }
  /** Takes the mark of a list item and the space after it. */
  item(): Around | undefined {
    const mark = this.itemMark();
    if (!mark) return;
    const to = this.indent() + mark.length;
    this.skip(this.indent());
    this.step(mark.length);
    // The page counts a tab here as if the line began with this item, but only the space it takes off.
    const drawn = new Line(this.text.slice(this.at));
    drawn.col = to;
    const empty = this.blank();
    let gap = drawn.indent();
    if (empty || gap > 4) {
      gap = 1;
      const tab = this.text[this.at] === "\t";
      this.skip(1);
      if (tab) this.pad = 3 - (to % 4);
    } else this.skip(this.indent());
    return { indent: to + gap, empty, mark: mark.slice(-1) };
  }
  private step(n: number) {
    this.at += n;
    this.col += n;
  }
}

/** Another mark under an item with nothing yet begins a list beside it, not inside. */
function otherList(line: Line, mark: string) {
  const next = line.itemMark();
  return line.indent() < 4 && !!next && !next.endsWith(mark);
}

/** Only a table starting on the first line leaves no words for a heading. */
function startsTable(head: string, second: string) {
  if (!second.includes("-")) return false;
  const columns = second
    .trim()
    .replace(/^\||\|$/g, "")
    .split("|");
  if (!columns.every((cell) => /^:?-+:?$/.test(cell.trim()))) return false;
  const row = head.trim().replace(/^\||\|$/g, "");
  // An escaped pipe or an empty tail after the last pipe adds no cell.
  let cells = 1;
  for (let i = 0; i < row.length - 1; i++) {
    if (row[i] === "|" && row[i - 1] !== "\\") cells++;
  }
  if (cells > columns.length) return false;
  // A line of just dashes at the end of a heading makes no table unless a row follows.
  return /^-+[ \t\r]*$/.test(second) ? "needsRow" : true;
}

/** How many of the open quotes and items go on in this line. Takes their marks. */
function goingOn(open: Around[], line: Line) {
  for (const [i, c] of open.entries()) {
    if (c.quote) {
      if (!line.quote()) return i;
    } else if (line.blank()) {
      // The page ends the whole list here, not only the item.
      if (c.empty) return open.findIndex((around) => !around.quote);
    } else if (line.indent() < c.indent || (c.empty && otherList(line, c.mark))) return i;
    else {
      line.skip(c.indent);
      c.empty = false;
    }
  }
  return open.length;
}

/** isCode says of each line of a text, asked for in order, whether it belongs to a block of code. */
export function lineReader() {
  let open: Around[] = [];
  let paragraph: { head: string; table: boolean | "needsRow" } | undefined;
  let fence = "";

  const closeTo = (n: number) => {
    paragraph = undefined;
    fence = "";
    open = open.slice(0, n);
  };
  let task = -1;
  let startsBlock = false;
  const isCode = (text: string) => {
    task = -1;
    startsBlock = true;
    const line = new Line(text);
    if (open.length > most) return true;
    let matched = goingOn(open, line);
    if (fence && matched === open.length) {
      const words = line.words().trimEnd();
      if (line.indent() < 4 && words.startsWith(fence) && !words.replaceAll(fence.charAt(0), "")) closeTo(matched);
      return true;
    }
    while (!line.blank() && open.length <= most) {
      const parent = open[matched - 1];
      const first = parent && !parent.quote && !parent.started;
      if (parent) parent.started = true;
      if (line.indent() >= 4) {
        if (paragraph) break;
        closeTo(matched);
        return true;
      }
      const words = line.words();
      // With no heading left above it, a lone dash can start a list.
      if (paragraph?.table === true && matched === open.length && /^-[ \t\r]*$/.test(words)) closeTo(matched);
      const inside = paragraph && matched === open.length;
      const starts = fenceMark.exec(words)?.[0];
      if (starts || heading.test(words) || rule.test(words) || (inside && underline.test(words))) {
        closeTo(matched);
        fence = starts ?? "";
        return !!starts;
      }
      let next: Around | undefined;
      if (line.quote()) next = { quote: true, indent: 0, empty: false, mark: "" };
      else if (!inside || !/^(?:(?:[-+*]|\d+[.)])[ \t\r]*$|0*(?:[2-9]|1\d|0[.)]))/.test(words)) next = line.item();
      if (!next) {
        if (first && /^\[[ \txX]\]/.test(words)) task = text.length - words.length;
        break;
      }
      closeTo(matched);
      open.push(next);
      matched++;
    }
    if (line.blank() || !paragraph) closeTo(matched);
    if (!line.blank()) {
      startsBlock = !paragraph;
      if (!paragraph) paragraph = { head: line.words(), table: false };
      else if (paragraph.table === "needsRow") paragraph.table = true;
      else if (paragraph.head) {
        paragraph.table = startsTable(paragraph.head, line.words());
        paragraph.head = "";
      }
    }
    return false;
  };
  return {
    isCode,
    startsBlock: () => startsBlock,
    taskStart: () => task,
    tableRow: () => paragraph?.table === true,
    /** The line read last was no paragraph after all, as an address's definition. */
    endParagraph: () => {
      paragraph = undefined;
    },
  };
}
