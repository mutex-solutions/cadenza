/** Give every plausible handle a participant so a missing person cannot hide a bad match. */
import cases from "../../../../../internal/kernel/mention/testdata/names.json";

// All exclusions, plus positive controls that don't need a Markdown renderer.
const prose = cases.filter((row) => !row.names.length || !/[<>|*_~`\n]/.test(row.text));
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

/** What a post's page holds once its Markdown is drawn, and the names of @ma, @mai and @lan that light up in it. */
export const drawnMentions: { html: string; lit: string[] }[] = [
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
