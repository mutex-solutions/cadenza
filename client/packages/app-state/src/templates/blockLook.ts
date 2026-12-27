// Whether a block of your own can take the look of the page around it. Its author's colours always stay.

/** Words in a value of `color` or `background` that name no colour. */
const PLAIN = new Set(
  (
    "none transparent inherit initial unset revert revert-layer currentcolor important no-repeat repeat repeat-x repeat-y " +
    "center top bottom left right cover contain fixed scroll local auto border-box padding-box content-box text"
  ).split(" "),
);

function namesColor(value: string): boolean {
  if (value.includes("#")) return true;
  const words = value.replace(/[\d.]+[a-z%]*/g, "").match(/[a-z][a-z-]*/g) ?? [];
  return words.some((word) => !PLAIN.has(word));
}

/** Whether these declarations name a text colour without what is behind it, or the other way round. */
function namesHalf(declarations: string): boolean {
  const named = { text: false, behind: false };
  for (const line of declarations.toLowerCase().split(";")) {
    const [, property = "", value = ""] = /(?:^|[\s/])(color|background|background-color|background-image)\s*:([^:]*)/.exec(line) ?? [];
    if (property && namesColor(value)) named[property === "color" ? "text" : "behind"] = true;
  }
  return named.text !== named.behind;
}

/**
 * Whether a filled block keeps the white paper it was made on. One that names, say, dark grey text and nothing behind it
 * could not be read on a dark page. One that names no colours, always both, or the theme's own variables takes the page's.
 */
export function keepsPaper(html: string): boolean {
  if (/var\(\s*--cz-/.test(html)) return false;
  const [first = "", ...rest] = html.split(/<script/i);
  const page = [first, ...rest.map((part) => part.slice(part.search(/<\/script/i) + 1 || part.length))].join("");
  const sheets = page
    .split(/<style/i)
    .slice(1)
    .map((part) => part.split(/<\/style/i, 1)[0] ?? "");
  if (sheets.some((css) => css.split(/[{}]/).some(namesHalf))) return true;
  return (page.match(/<[^<>]*>/g) ?? []).some(
    (tag) =>
      /\s(bgcolor|color|text)=/i.test(tag) || namesHalf(/\sstyle="([^"]*)"/i.exec(tag)?.[1] ?? /\sstyle='([^']*)'/i.exec(tag)?.[1] ?? ""),
  );
}
