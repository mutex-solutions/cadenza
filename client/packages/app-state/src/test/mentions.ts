/** Give every plausible handle a participant so a missing person cannot hide a bad match. */
import cases from "../../../../../internal/kernel/mention/testdata/names.json";

// All exclusions but the rows marked as not followed by the apps yet, plus positive controls that don't need a Markdown renderer.
const prose = cases.filter((row) => !("apps" in row) && (!row.names.length || !/[<>|*_~`\n]/.test(row.text)));
export const mentionCases = prose.map(({ text, why, names }) => {
  const handles = new Set<string>();
  for (const [word] of text.matchAll(/@[a-z0-9_.-]+/gi)) {
    for (let end = 3; end <= word.length; end++) handles.add(word.slice(1, end).toLowerCase());
  }
  return { text, why, expected: names.map((name) => `@${name}`), handles: [...handles] };
});
