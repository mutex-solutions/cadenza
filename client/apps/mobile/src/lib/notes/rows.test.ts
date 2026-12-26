import { describe, expect, it } from "vitest";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { draftRowWords, draftsWithRow, phoneNoteRows, shownDrafts } from "./rows";
import { PHONE, type NoteRecord } from "./store";

const note = (key: string, o: Partial<NoteRecord> = {}): NoteRecord => ({
  key,
  text: { title: key, body: "", files: [] },
  updatedAt: 1,
  ...o,
});
const draft = (id: string, o: Partial<DraftSummary> = {}) => ({ id, title: id, updated_at: 1, ...o }) as DraftSummary;

describe("phoneNoteRows", () => {
  it("lists the phone's own notes and those a source has not got yet, newest first", () => {
    const rows = phoneNoteRows(
      {
        [PHONE]: [note("mine", { updatedAt: 2 })],
        home: [
          note("waiting", { unsent: true, updatedAt: 3 }),
          note("sent", { unsent: false }),
          note("canvas", { unsent: true, artifactId: "t1" }),
        ],
      },
      () => "Home",
    );
    expect(rows.map((r) => [r.key, r.line])).toEqual([
      ["waiting", "Saved on this phone · goes to Home"],
      ["mine", "This phone only"],
    ]);
  });

  it("lists the words you had not sent to a note its owner closed to you", () => {
    const rows = phoneNoteRows({ home: [note("theirs", { unsent: true, artifactId: "t1", closed: true })] }, () => "Home");
    expect(rows.map((r) => [r.key, r.line])).toEqual([["theirs", "Saved on this phone · no longer shared with you"]]);
  });

  it("names a note without a title by its first line", () => {
    const rows = phoneNoteRows(
      {
        [PHONE]: [
          note("a", { text: { title: " ", body: "# Milk\neggs", files: [] } }),
          note("b", { text: { title: "", body: "", files: [] } }),
        ],
      },
      () => undefined,
    );
    expect(rows.map((r) => r.title)).toEqual(["Milk", "Untitled note"]);
  });
});

describe("a source's drafts", () => {
  it("get a row when no canvas is behind them and the phone shows no row of its own", () => {
    const list = [
      draft("new", { live: true }),
      draft("kept", { live: true, artifact_id: "t1" }),
      draft("old"),
      draft("here", { live: true }),
    ];
    expect(shownDrafts(list, new Set(["here"])).map((d) => d.id)).toEqual(["new", "old"]);
  });

  it("get none once the note became a canvas, also from a list read before that", () => {
    const byPlace = {
      home: [
        note("left", { draftId: "d1", artifactId: "t1", unsent: false }),
        note("waiting", { draftId: "d2", unsent: true }),
        note("sent", { draftId: "d3", unsent: false }),
      ],
    };
    const withRow = draftsWithRow(
      byPlace,
      phoneNoteRows(byPlace, () => "Home"),
    );
    expect(shownDrafts([draft("d1"), draft("d2"), draft("d3")], withRow).map((d) => d.id)).toEqual(["d3"]);
  });

  it("are called drafts only on a source that still publishes", () => {
    expect(draftRowWords({ title: " " }, false)).toEqual({
      title: "Untitled canvas",
      kind: "Draft · not published",
      label: "Untitled canvas, draft, not published",
    });
    expect(draftRowWords({ title: "Plan" }, true)).toEqual({ title: "Plan", label: "Plan, note, only you" });
  });

  it("says which source a row is in when told one", () => {
    expect(draftRowWords({ title: "Plan" }, false, " in Work")).toEqual({
      title: "Plan",
      kind: "Draft in Work · not published",
      label: "Plan, draft in Work, not published",
    });
    expect(draftRowWords({ title: "Plan" }, true, " in Work")).toEqual({
      title: "Plan",
      kind: "Note in Work",
      label: "Plan, note in Work, only you",
    });
  });
});
