// The documents the browser tests run on: one long page of everyday Markdown, and short texts whose bytes are easy to
// damage (line endings, odd spaces, marks that can be stored in two ways).

/** The name the long page uses for its picture; the page shows a drawing for it. */
export const PICTURE_NAME = "plan.svg";

const PICTURE_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" width="320" height="120" viewBox="0 0 320 120">' +
  '<rect width="320" height="120" fill="#d7e3f4"/><circle cx="60" cy="60" r="36" fill="#f08a4b"/>' +
  '<path d="M110 100 L180 30 L230 80 L260 55 L310 100 Z" fill="#3f6fb5"/></svg>';

/** The address a picture name is drawn from. Unknown names get nothing, as an unattached file would. */
export function pictureUrl(name: string): string | null {
  return name === PICTURE_NAME ? `data:image/svg+xml,${encodeURIComponent(PICTURE_SVG)}` : null;
}

const SENTENCES = [
  "Tiếng Việt được gõ bằng Telex hoặc VNI, và từng dấu phải ở lại đúng chỗ.",
  "The quick brown fox jumps over the lazy dog, then **stops** to read the *notes*.",
  "Một trang ghi chú phải mở nhanh, gõ mượt và không bao giờ làm mất chữ.",
  "Agents edit the same page, so `text in` must equal `text out`, byte for byte.",
  "Hôm nay trời đẹp quá, mình đi uống cà phê sữa đá ở quán quen nhé.",
  "A [link](https://example.com/a?b=c) and ~~struck~~ words sit in one line.",
];

const BLOCK = (n: number): string[] => [
  `## Phần ${n}: việc cần làm`,
  "",
  SENTENCES[n % SENTENCES.length] ?? "",
  SENTENCES[(n + 1) % SENTENCES.length] ?? "",
  "",
  `- [ ] Kiểm tra số liệu hoàn tiền ${n}`,
  `- [x] Ghi lại luồng thanh toán ${n}`,
  "- [ ] Ask Codex for a dry run",
  "",
  "| Việc | Ai | Hạn |",
  "| --- | --- | ---: |",
  `| Bản nháp ${n} | Long | thứ Sáu |`,
  "| Review | Hiền | thứ Hai |",
  "",
  "1. First step",
  "2. Second step",
  "   - nested *bullet* with trailing spaces  ",
  "",
  "> Ghi nhớ: không tự ý sửa chữ của người khác.",
  "",
  "```ts",
  `const part${n} = "kept as typed";\t// a tab`,
  "```",
  "",
];

/** A page of exactly `lines` lines: a title, one picture, then repeated everyday blocks. */
export function sampleDoc(lines = 2000): string {
  const out = ["# Sổ tay ra mắt", "", `![Sơ đồ](${PICTURE_NAME})`, ""];
  for (let n = 1; out.length < lines; n++) out.push(...BLOCK(n));
  return out.slice(0, lines).join("\n");
}

/** Texts that must come back unchanged. Each name says what is easy to lose. */
export const BYTE_FIXTURES: Record<string, string> = {
  empty: "",
  "one-line": "one line, no end of line",
  "ends-with-newline": "a line\n",
  "blank-lines-at-both-ends": "\n\n  text  \n\n\n",
  "windows-line-ends": "# Title\r\n\r\n- [ ] one\r\n- [x] two\r\n",
  "mixed-line-ends": "unix\nwindows\r\nold mac\rstill the same line\n",
  "tabs-and-trailing-spaces": "\tindented\twith tabs  \n    four spaces   \n",
  "no-break-and-zero-width": "a\u00a0b\u200bc\u200dd\u2060e\ufefff",
  "byte-order-mark": "\ufeff# Title\ntext",
  "vietnamese-precomposed": "Tiếng Việt được gõ ở đây, ưu tiên chữ đúng dấu.",
  "vietnamese-decomposed": "Tiếng Việt được".normalize("NFD"),
  "emoji-and-flags": "👩‍👩‍👧‍👦 🇻🇳 👍🏽 𝒳 🧑🏻‍💻",
  "right-to-left": "abc \u05e9\u05dc\u05d5\u05dd \u202edef\u202c ghi",
  "markdown-kept-as-typed": "* star list\n+ plus list\n__bold__ and **bold**\n|a|b|\n|-|-|\n|  wide   |x|\n\n\n1) one\n",
  "html-and-entities": '<div class="x">&amp; &lt;b&gt; <!-- note --></div>\n&nbsp;\n',
  "long-line": `${"từ ".repeat(3000)}hết`,
};
