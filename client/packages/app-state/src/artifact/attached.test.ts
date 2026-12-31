import { describe, expect, it } from "vitest";
import { attachedFile, attachFiles } from "./attached.ts";
import shared from "./inline-pictures.json" with { type: "json" };
import { markdownBlocks } from "./markdown-preview.ts";

const file = (name: string, sha256 = name) => ({ name, sha256, type: "image/webp", size: 1 });

describe("the files attached to a canvas", () => {
  // internal/usecase/library/ports_render_test.go runs the same cases on what the server publishes.
  it.each(shared.cases)("previews $image as the file the server publishes", ({ image, sha256 }) => {
    const shown = markdownBlocks(`![pic](${image})`, shared.files).flatMap((b) => (b.kind === "file" ? [b.file.sha256] : []));
    expect(shown).toEqual(sha256 ? [sha256] : []);
  });

  it("takes a stray % in a name as written", () => {
    expect(attachedFile([file("100%.webp")], "100%.webp")?.name).toBe("100%.webp");
  });

  it("gives a file whose name is taken a name of its own", () => {
    const names = (fs: { name: string }[]) => fs.map((f) => f.name);
    const first = attachFiles([], [file("image.webp", "a"), file("image.webp", "b"), file("notes", "c")]);
    expect(names(first)).toEqual(["image.webp", "image-2.webp", "notes"]);
    expect(names(attachFiles(first, [file("image.webp", "d"), file("notes", "e"), file(".env", "f")]))).toEqual([
      ...names(first),
      "image-3.webp",
      "notes-2",
      ".env",
    ]);
    expect(first.map((f) => f.sha256)).toEqual(["a", "b", "c"]);
  });

  it("keeps the number of a long name that is taken, in as many bytes as a name may have", () => {
    const long = `${"a".repeat(250)}.webp`;
    const names = attachFiles([], [file(long, "a"), file(long, "b"), file(long, "c")]).map((f) => f.name);
    expect(names).toEqual([long, `${"a".repeat(248)}-2.webp`, `${"a".repeat(248)}-3.webp`]);
  });
});
