import { describe, expect, it } from "vitest";
import { countWaiting, leavingWords } from "./leaving.ts";
import { wordsKey, type Words } from "./unsent.ts";

const list = (...texts: string[]) => JSON.stringify(texts.map((text, i) => ({ id: `c${i}`, text })));

describe("what a sign-out would delete", () => {
  it("counts answers, also those in the queue, corrections and requests for changes", () => {
    const kept: [string, Words][] = [
      [wordsKey.answer("q_1"), { note: "Monday" }],
      [wordsKey.answer("q_2"), { choice: "Red", queued: "1" }],
      [wordsKey.again("q_3"), { note: "Tuesday" }],
      [wordsKey.changes("q_4"), { text: "Shorter", failed: "1" }],
    ];
    expect(countWaiting(kept, 0)).toEqual({ answers: 4, comments: 0, canvases: 0 });
  });

  it("counts each comment: written, collected, and begun on a part", () => {
    const kept: [string, Words][] = [
      [wordsKey.comment("p_1"), { text: "One" }],
      [wordsKey.comments("p_1"), { list: list("Two", "Three") }],
      [wordsKey.spots("p_1"), { list: list("Four") }],
    ];
    expect(countWaiting(kept, 0).comments).toBe(4);
  });

  it("counts comments that are files without words: collected, and begun on a part", () => {
    const ref = { sha256: "a".repeat(64), name: "photo.webp", size: 10, type: "image/webp" };
    const begun = { id: "0:b1", text: "", files: [{ id: "f1", name: "a.pdf", size: 1, type: "" }] };
    const kept: [string, Words][] = [
      [wordsKey.comments("p_1"), { list: JSON.stringify([{ id: "c1", text: "", files: [ref] }]) }],
      [wordsKey.spots("p_1"), { list: JSON.stringify([begun]) }],
    ];
    expect(countWaiting(kept, 0).comments).toBe(2);
  });

  it("counts a waiting comment that is half changed as one comment, not also as an answer", () => {
    const kept: [string, Words][] = [
      [wordsKey.comments("p_1"), { list: list("Two") }],
      // How the web keeps the change until Add to queue (CommentDialog).
      ["c0.edit", { text: "Two, and shorter" }],
    ];
    expect(countWaiting(kept, 0)).toEqual({ answers: 0, comments: 1, canvases: 0 });
  });

  it("counts words once that the page and the device both hold, also when only one of them says something", () => {
    const kept: [string, Words][] = [
      [wordsKey.answer("q_1"), { note: "Monday" }],
      [wordsKey.answer("q_1"), { note: "Monday or Tuesday" }],
      [wordsKey.answer("q_2"), { note: " " }],
      [wordsKey.answer("q_2"), { note: "Red" }],
      [wordsKey.comments("p_1"), { list: list("Two") }],
      [wordsKey.comments("p_1"), { list: list("Two", "Three") }],
    ];
    expect(countWaiting(kept, 0)).toEqual({ answers: 2, comments: 2, canvases: 0 });
  });

  it("counts nothing without words, and a send under way only once", () => {
    const kept: [string, Words][] = [
      [wordsKey.answer("q_1"), { note: "  ", to: "s_1" }],
      [wordsKey.comment("p_1"), { text: "", part: "0:" }],
      [wordsKey.comments("p_1"), { list: "{cut" }],
      [wordsKey.answer("q_2"), { note: "Monday", queued: "1" }],
      [wordsKey.send("t_1"), { send_id: "s_1", body: "{}", list: list("Two"), text: "Shorter" }],
    ];
    expect(countWaiting(kept, 0)).toEqual({ answers: 1, comments: 0, canvases: 0 });
  });
});

describe("the question", () => {
  it("names what goes, and has nothing to ask when nothing waits", () => {
    const ask = (answers: number, comments: number, canvases: number) =>
      leavingWords.lost({ answers, comments, canvases }, "Signing out", "browser");
    expect(ask(0, 0, 0)).toBe("");
    expect(ask(2, 1, 1)).toBe("Not sent yet: 2 answers, 1 comment and text in 1 canvas. Signing out deletes them from this browser.");
    expect(ask(0, 3, 2)).toBe("Not sent yet: 3 comments and text in 2 canvases. Signing out deletes them from this browser.");
    expect(leavingWords.lost({ answers: 0, comments: 0, canvases: 1, drawings: 2 }, "Signing out", "browser")).toBe(
      "Not sent yet: text in 1 canvas and 2 drawings. Signing out deletes them from this browser.",
    );
    expect(leavingWords.lost({ answers: 0, comments: 0, canvases: 0, forms: 1 }, "Signing out", "browser")).toBe(
      "Not sent yet: 1 filled-in form. Signing out deletes it from this browser.",
    );
    expect(leavingWords.lost({ answers: 1, comments: 0, canvases: 0 }, "Removing it", "phone")).toBe(
      "Not sent yet: 1 answer. Removing it deletes it from this phone.",
    );
  });
});
