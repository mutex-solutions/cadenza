import { build } from "esbuild";
import { S } from "@cadenza/strings";
import { noteEditor } from "@cadenza/strings/noteEditor";
import { describe, expect, it } from "vitest";

/** What a bundle of the editor holds: its code, and the files of the package of words that are in it. */
async function bundled(entry: string, external: string[] = []) {
  const out = await build({
    entryPoints: [new URL(entry, import.meta.url).pathname],
    bundle: true,
    external,
    format: "esm",
    charset: "utf8",
    platform: "browser",
    metafile: true,
    write: false,
    logLevel: "silent",
  });
  const files = Object.values(out.metafile.outputs).flatMap((o) => Object.entries(o.inputs));
  return {
    code: out.outputFiles[0]!.text,
    words: files.flatMap(([name, { bytesInOutput }]) => (bytesInOutput ? (/\/strings\/src\/(.+)$/.exec(name)?.[1] ?? []) : [])).sort(),
  };
}

/** The sentences of a screen: more than one word, so that none is also a name in the code. */
function sentences(words: unknown): string[] {
  if (typeof words === "string") return /\S \S/.test(words) ? [words] : [];
  return typeof words === "object" && words ? Object.values(words).flatMap(sentences) : [];
}

// The phone's page is a committed file built from this code: with the words of another screen in it, every change to
// those words would make the file stale.
describe.each([
  ["the phone's page", "./phone/main.ts"],
  ["the web's editor", "./index.ts"],
])("%s", (_, entry) => {
  it("holds the editor's own words, and stays the same when the words of another screen change", async () => {
    const { code, words } = await bundled(entry);
    expect(words).toEqual(["screens/noteEditor.ts", "untitledCanvas.ts"]);
    const own = sentences(noteEditor);
    expect(own.filter((w) => !code.includes(w))).toEqual([]);
    // Vim itself says “No matches found”. Keep the full input check above, but look
    // for other screens’ sentences in the editor without Vim’s own messages.
    const editor = await bundled(entry, ["@replit/codemirror-vim-core"]);
    for (const [screen, its] of Object.entries(S)) {
      expect(
        sentences(its).filter((w) => !own.includes(w) && editor.code.includes(w)),
        `words of "${screen}"`,
      ).toEqual([]);
    }
  });
});
