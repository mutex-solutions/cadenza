/** Give every plausible handle a participant so a missing person cannot hide a bad match. */
import cases from "../../../../../internal/kernel/mention/testdata/names.json";

// All exclusions, plus positive controls that don't need a Markdown renderer.
const prose = cases.filter(
  (row) => !row.names.length || row.text.startsWith("</") || !/[<>|*_~`\n]/.test(row.text.replace(/(\w)_(?=\w)/g, "$1")),
);
export const mentionCases = prose.map(({ text, why, names }) => {
  const handles = new Set<string>();
  for (const [word] of text.matchAll(/@[a-z0-9_.-]+/gi)) {
    for (let end = 3; end <= word.length; end++) handles.add(word.slice(1, end).toLowerCase());
  }
  return { text, why, expected: names.map((name) => `@${name}`), handles: [...handles] };
});

/** The same for a drawn page. It holds code of a list in a <pre>: that is told from the list marks only in a raw reply. */
export const drawnCases = mentionCases.filter(({ text, expected }) => expected.length || !/^[-+*](?:\s*\n(?!\n)| \*\t)/.test(text));

/** Names in lists, quotes and paragraphs of several lines, as a raw reply holds them. In a drawn page they are in parts. */
export const severalLines = cases.filter((row) => row.names.length && row.text.includes("\n") && !/[<|_~`]|>@/.test(row.text));

// Pair the server's paragraph contents with the names expected for the original Markdown.
function page(text: string, html: string) {
  const row = cases.find((item) => item.text === text);
  if (!row) throw new Error(`Missing mention fixture: ${text}`);
  return { html, lit: row.names.map((name) => `@${name}`) };
}

/** What a post's page holds once its Markdown is drawn, and the names that light up in it. */
export const drawnMentions: { html: string; lit: string[] }[] = [
  page("</span title='note'>\n@mai", "&lt;/span title='note'&gt;\n@mai"),
  page("Ask _@mai_-</ span>next", "Ask <em>@mai</em>-&lt;/ span&gt;next"),
  page("Ask _@mai_-</span>next", "Ask <em>@mai</em>-<!-- raw HTML omitted -->next"),
  page("<`@a..b> @mai `", "&lt;<code>@a..b&gt; @mai </code>"),
  page("<`@a-> @mai `", "&lt;<code>@a-&gt; @mai </code>"),
  page("<`@a-b> @mai `", '<a href="mailto:%60@a-b">`@a-b</a> @mai `'),
  page("_@mai_-<a@b.>", "<em>@mai</em>-&lt;a@b.&gt;"),
  page("_@mai_-<abcdefghijklmnopqrstuvwxyz12345678:note>", "<em>@mai</em>-&lt;abcdefghijklmnopqrstuvwxyz12345678:note&gt;"),
  page("_@mai_-", "<em>@mai</em>-"),
  // The server parts an @ from its word where the two are no name.
  page("\\@tam", "@<!-- -->tam"),
  page("<b>@hoa</b>", "<!-- raw HTML omitted -->@<!-- -->hoa<!-- raw HTML omitted -->"),
  page("&commat;bao and &#64;lan and &#x40;mai", "@<!-- -->bao and @<!-- -->lan and @<!-- -->mai"),
  page("*word*@anh", "<em>word</em>@<!-- -->anh"),
  page("[@thu][ref], so ask @thu", "[@<!-- -->thu][<!-- -->ref], so ask @thu"),
  // And brackets from those before them, so that they are read as no link and no address of one.
  page("@mai [@thu][ref]: x @lan", "@mai [@<!-- -->thu][<!-- -->ref]: x @lan"),
  page("([@thu]\\[ref])", "([@thu][<!-- -->ref])"),
  { html: "@ma<strong>i</strong>", lit: [] },
  { html: "<em>@ma</em>i", lit: [] },
  { html: "@ma<!-- note -->i", lit: [] },
  { html: "<strong><del>@ma</del></strong><span><em>i</em></span>", lit: [] },
  { html: '@ma<a href="/u">i</a> @lan<b><code>h</code></b>', lit: [] },
  { html: '@ma<img alt="i" src="x">', lit: [] },
  { html: "@ma<em>-tran</em>", lit: [] },
  { html: "<strong>@mai</strong>. Ask @lan<br>next", lit: ["@mai", "@lan"] },
  { html: "<strong>@mai</strong> and <em>@lan</em>-- so", lit: ["@mai", "@lan"] },
  { html: "<em>@mai</em>’s, <strong>@lan</strong>", lit: ["@mai", "@lan"] },
];
