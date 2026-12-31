/** One line of a unified diff, ready to draw. */
export interface DiffRow {
  kind: "file" | "hunk" | "add" | "del" | "ctx" | "meta";
  text: string;
  /** Line number in the old file (del, ctx). */
  old?: number;
  /** Line number in the new file (add, ctx). */
  new?: number;
  /** In a diff of several files: the one the line is in, by its new name, or the old one of a deleted file. */
  file?: string;
}

const HUNK = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/;

/** The path in a header line, without the time some programs write after it. git puts one with letters outside ASCII in quotes. */
function pathIn(header: string): string {
  const path = header.slice(4).split("\t")[0] ?? "";
  if (!/^".*"$/.test(path)) return path;
  const plain = path
    .slice(1, -1)
    .replace(/%/g, "%25")
    .replace(/\\(\d{3}|.)/g, (_, c: string) => (c.length > 1 ? `%${parseInt(c, 8).toString(16)}` : c));
  try {
    return decodeURIComponent(plain);
  } catch {
    return path;
  }
}

/** The file two header lines name, without the a/ and b/ git puts before it. */
function fileOf(from: string, to: string): string {
  const none = "/dev/null";
  const git = (from.startsWith("a/") || from === none) && (to.startsWith("b/") || to === none);
  const path = to === none ? from : to;
  return git ? path.slice(2) : path;
}

/**
 * Parses unified diff text. Lines inside a hunk are counted against the hunk header, so a removed line that
 * starts with "--" is not taken for a file header.
 * The server reads the files the same way (internal/template/diff_files.go); both test testdata/diff-files.json there.
 */
export function parseDiff(text: string): DiffRow[] {
  const lines = text.split("\n");
  if (lines.length > 1 && lines[lines.length - 1] === "") lines.pop();
  const rows: DiffRow[] = [];
  let oldN = 0;
  let newN = 0;
  let oldLeft = 0;
  let newLeft = 0;
  let from = "";
  let file = "";
  const files = new Set<string>();
  for (const raw of lines) {
    const line = raw.replace(/\r$/, "");
    const inHunk = oldLeft > 0 || newLeft > 0;
    const m = HUNK.exec(line);
    if (m && !inHunk) {
      oldN = Number(m[1]);
      newN = Number(m[3]);
      oldLeft = m[2] === undefined ? 1 : Number(m[2]);
      newLeft = m[4] === undefined ? 1 : Number(m[4]);
      rows.push({ kind: "hunk", text: line });
      continue;
    }
    if (!inHunk) {
      if (line.startsWith("--- ")) from = pathIn(line);
      else if (line.startsWith("+++ ")) files.add((file = fileOf(from, pathIn(line))));
      rows.push({ kind: line.startsWith("---") || line.startsWith("+++") ? "file" : "meta", text: line });
      continue;
    }
    const sign = line[0];
    const body = line.slice(1);
    if (sign === "+") {
      rows.push({ kind: "add", text: body, new: newN++, file });
      newLeft--;
    } else if (sign === "-") {
      rows.push({ kind: "del", text: body, old: oldN++, file });
      oldLeft--;
    } else if (sign === "\\") {
      rows.push({ kind: "meta", text: line });
    } else {
      rows.push({ kind: "ctx", text: sign === " " ? body : line, old: oldN++, new: newN++, file });
      oldLeft--;
      newLeft--;
    }
  }
  if (files.size < 2) for (const r of rows) delete r.file;
  return rows;
}
