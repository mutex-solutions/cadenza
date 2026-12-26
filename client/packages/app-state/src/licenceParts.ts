// The licence file made for the programs, as text to read on a screen of any width.

const RULE = /^={9,}$/m;
const MAKERS_NOTE = /^This file is generated: .*$/m;
/** A line at least this long was broken because the file is narrow; a shorter one ends there on purpose. */
const FULL = 45;
const OWN_LINE = /^(?:[-*•]|\(?(?:\d+|[a-z]|[ivx]+)[.)])\s|^(?:Copyright|\(c\)|©)|^(?:go|npm|android|ios|native|font) \S/i;

/** One paragraph with its lines joined; list items, copyright lines and names of packages stay on lines of their own. */
function flow(paragraph: string): string {
  let before = "";
  let out = "";
  for (const raw of paragraph.split("\n")) {
    const line = raw.trim();
    const joins = before.length >= FULL && !OWN_LINE.test(line);
    out += (out && (joins ? " " : "\n")) + line;
    before = line;
  }
  return out;
}

/** What is in the programs, then each licence text for itself. The rules between them and the note for its makers are left out. */
export function licenceParts(text: string): string[] {
  const [list = "", ...licences] = text.replace(MAKERS_NOTE, "").split(RULE);
  const read = licences.map((part) =>
    part
      .trim()
      .split(/\n\s*\n/)
      .map(flow)
      .join("\n\n"),
  );
  return [list.trim(), ...read].filter(Boolean);
}
