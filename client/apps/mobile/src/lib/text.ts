const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " ", "#39": "'" };

/**
 * Turns sanitized server HTML (question text, summaries) into plain text for
 * native Text views: block ends become line breaks, tags are dropped and
 * entities decoded. Output is only ever shown as text, never as HTML.
 */
export function htmlToText(html: string): string {
  return textRuns(html)
    .map((r) => r.text)
    .join("");
}

/** A stretch of a text that looks the same; url: where a link leads, only ever a web address. */
export interface TextRun {
  text: string;
  bold?: boolean;
  italic?: boolean;
  code?: boolean;
  url?: string;
}

/** Characters no text has a use for, standing in for a tag while the text around it is put right. */
const MARKS = { on: "\uE000", off: "\uE001" };
const LOOKS: Record<string, "bold" | "italic" | "code"> = { b: "bold", strong: "bold", i: "italic", em: "italic", code: "code" };

/** The same text in stretches, with its bold and italic words, its code and its links. */
export function textRuns(html: string): TextRun[] {
  // What each mark stands for, in order: nothing below moves one past another.
  const tags: { look?: "bold" | "italic" | "code"; url?: string }[] = [];
  const text = plain(
    html
      .replace(/[\uE000\uE001]/g, "")
      .replace(/<\s*(script|style)[^>]*>[\s\S]*?<\s*\/\s*\1\s*>/gi, "")
      .replace(/<\s*(\/?)\s*(a|b|strong|i|em|code)(\s[^>]*)?>/gi, (_, end: string, name: string, more = "") => {
        const url = decoded(/\shref\s*=\s*"([^"]*)"/i.exec(more as string)?.[1] ?? "");
        tags.push({ look: LOOKS[name.toLowerCase()], ...(/^https?:\/\//i.test(url) ? { url } : {}) });
        return end ? MARKS.off : MARKS.on;
      }),
  );
  const depth = { bold: 0, italic: 0, code: 0 };
  let url: string | undefined;
  const runs: TextRun[] = [];
  for (const piece of text.split(/([\uE000\uE001])/)) {
    if (piece === MARKS.on || piece === MARKS.off) {
      const tag = tags.shift();
      const on = piece === MARKS.on;
      if (tag?.look) depth[tag.look] = Math.max(0, depth[tag.look] + (on ? 1 : -1));
      else url = on ? tag?.url : undefined;
    } else if (piece) {
      runs.push({
        text: piece,
        ...(depth.bold ? { bold: true } : {}),
        ...(depth.italic ? { italic: true } : {}),
        ...(depth.code ? { code: true } : {}),
        ...(url ? { url } : {}),
      });
    }
  }
  return runs;
}

function plain(html: string): string {
  return decoded(
    html
      .replace(/<\s*br\s*\/?>/gi, "\n")
      .replace(/<\s*li[^>]*>/gi, "• ")
      .replace(/<\s*\/\s*(p|div|li|h[1-6]|pre|blockquote|tr)\s*>/gi, "\n")
      .replace(/<[^>]*>/g, ""),
  )
    .replace(/[ \t]+\n/g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

function decoded(text: string): string {
  return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z0-9]+);/gi, (m, e: string) => {
    const k = e.toLowerCase();
    if (k.startsWith("#x")) return safeChar(parseInt(k.slice(2), 16), m);
    if (k.startsWith("#") && k !== "#39") return safeChar(parseInt(k.slice(1), 10), m);
    return ENTITIES[k] ?? m;
  });
}

function safeChar(code: number, fallback: string): string {
  // A mark (MARKS) spelled as an entity is dropped as well, or it would move the links after it.
  if (code === 0xe000 || code === 0xe001) return "";
  if (!Number.isFinite(code) || code <= 0 || code > 0x10ffff) return fallback;
  return String.fromCodePoint(code);
}
