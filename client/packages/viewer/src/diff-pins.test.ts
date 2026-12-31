// Comments on lines of a diff with several files: every file counts its lines anew.
import { beforeEach, describe, expect, it } from "vitest";
import cases from "../../../../internal/template/testdata/diff-files.json";
import { renderPost, type PostViewer } from "./core.ts";
import { slotAttachment } from "./test/fixtures.ts";
import { installIO, options } from "./test/setup.ts";
import type { Spot } from "./types.ts";

let el: HTMLElement;

function show(diff: string): PostViewer {
  el = document.createElement("div");
  document.body.replaceChildren(el);
  return renderPost(el, [slotAttachment("diff", { diff }, "diff")], options());
}

const rows = () => Array.from(el.querySelectorAll<HTMLElement>(".cz-line"));
/** The numbers of the lines that carry a pin, counted from the top. */
const pinned = () => rows().flatMap((r, i) => (r.querySelector(".cz-marker") ? [i] : []));

async function pick(v: PostViewer, row: number): Promise<Spot> {
  const p = v.pickSpot();
  const text = rows()[row]?.querySelector(".cz-line-text");
  for (const type of ["pointerdown", "pointerup", "click"]) text?.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }));
  return (await p) as Spot;
}

beforeEach(() => installIO(true));

describe("comments in a diff", () => {
  it.each(cases)("pins a comment to the line it was made on: $name", async ({ diff, lines }) => {
    const v = show(diff);
    for (const [i, l] of lines.entries()) {
      const spot = await pick(v, i);
      expect([spot.line, spot.side, spot.file ?? "", spot.quote]).toEqual([l.line, l.side, l.file, l.text]);
      v.setMarkers([{ id: "r1", label: "1", spot }]);
      expect(pinned(), `${l.file} ${l.line} ${l.side}`).toEqual([i]);
      v.setMarkers([]);
    }
  });

  const [several] = cases;
  const at = (file: string, line: number, side: string) =>
    several!.lines.findIndex((l) => l.file === file && l.line === line && l.side === side);

  it("pins a comment without a file by its words where only one line fits, and else where it always was", () => {
    const v = show(several!.diff);
    const pin = (quote: string) => {
      v.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, block: "diff", line: 1, side: "new", quote } }]);
      return pinned();
    };
    expect(pin("# New")).toEqual([at("docs/new.md", 1, "new")]);
    expect(pin("same after")).toEqual([at("src/app.go", 1, "new")]);
    expect(pin("in no file")).toEqual([at("src/app.go", 1, "new")]);
  });

  it("finds the line by its words when another pin already stands on it", () => {
    const v = show(several!.diff);
    const spot = { attachment: 0, block: "diff", line: 1, side: "new", quote: "# New" };
    v.setMarkers([
      { id: "r1", label: "1", spot },
      { id: "r2", label: "2", spot },
    ]);
    expect(rows()[at("docs/new.md", 1, "new")]!.querySelectorAll(".cz-marker")).toHaveLength(2);
  });
});
