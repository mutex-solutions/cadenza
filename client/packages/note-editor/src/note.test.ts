import { describe, expect, it } from "vitest";
import { joinNote, splitNote } from "./note.ts";

describe("a note's title is its first line", () => {
  it("gives title and body back exactly as they went in", () => {
    const bodies = ["", "one line", "\n\nstarts with blank lines\n", "windows\r\nlines\r\n", "\ttabs  \n", "# heading\n- [ ] task"];
    for (const title of ["", "Launch checklist", "  spaces kept  ", "Tiếng Việt"]) {
      for (const body of bodies) expect(splitNote(joinNote(title, body))).toEqual({ title, body });
    }
  });

  it("reads a text of one line as a title without a body", () => {
    expect(splitNote("only a title")).toEqual({ title: "only a title", body: "" });
    expect(splitNote("")).toEqual({ title: "", body: "" });
  });
});
