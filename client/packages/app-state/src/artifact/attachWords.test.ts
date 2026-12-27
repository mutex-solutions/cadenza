import { expect, it } from "vitest";
import { attachNote, attachWords, fileState, spokenFiles, whyFailed } from "./attachWords.ts";
import type { AttachedFile } from "./keptFiles.ts";

const file = (state: AttachedFile["state"], more: Partial<AttachedFile> = {}): AttachedFile => ({
  id: state,
  name: `${state}.png`,
  size: 241 * 1024,
  type: "image/png",
  part: 0.62,
  state,
  ...more,
});

it.each([
  ["ready", {}, "241 KB · ready"],
  ["up", {}, "241 KB · 62%"],
  ["waits", {}, "241 KB · waits"],
  ["gone", {}, "Not sent up"],
  ["failed", {}, "Not sent up"],
  ["failed", { why: "The file store is full." }, "Not sent up"],
] as const)("says how far a file is that is %s", (state, more, line) => {
  expect(fileState(file(state, more))).toBe(line);
});

it("says beside Attach what Send waits for", () => {
  expect(attachNote([], true)).toBeUndefined();
  expect(attachNote([file("ready"), file("failed")], false)).toBeUndefined();
  expect(attachNote([file("up"), file("ready")], true)).toBe("1 file still going up");
  expect(attachNote([file("up"), file("up")], false)).toBe("2 files still going up");
  expect(attachNote([file("ready")], true)).toBe(attachWords.needsWords);
  const away = file("waits", { why: "Can't reach the server." });
  expect(attachNote([away], false)).toBe("1 file waits for a connection");
  expect(attachNote([away, away], false)).toBe("2 files wait for a connection");
  // After a restart nothing was tried yet: there may be a connection.
  expect(attachNote([file("waits")], false)).toBeUndefined();
});

it("says each reason files failed for once, and whose it is when there are several", () => {
  const full = { why: "The file store is full." };
  expect(whyFailed([file("ready"), file("gone"), file("waits", full)])).toEqual([]);
  expect(whyFailed([file("failed", full), file("failed", full)])).toEqual(["The file store is full."]);
  expect(whyFailed([file("failed", full)], "The file store is full.")).toEqual([]);
  expect(
    whyFailed([file("failed", { ...full, name: "a" }), file("failed", { ...full, name: "b" }), file("failed", { why: "No.", name: "c" })]),
  ).toEqual(["a, b: The file store is full.", "c: No."]);
});

it("tells a screen reader the outcome once, and nothing while files go up", () => {
  expect(spokenFiles([])).toBe("");
  expect(spokenFiles([file("ready"), file("up")])).toBe("");
  expect(spokenFiles([file("ready")])).toBe("1 file ready");
  expect(spokenFiles([file("ready"), file("failed"), file("waits")])).toBe("failed.png, waits.png not sent up");
});

it("names what has to be added again", () => {
  expect(attachWords.lost(["a.png"])).toBe("Add a.png again, or remove it: not all of it was up.");
  expect(attachWords.lost(["a.png", "b.pdf"])).toBe("Add a.png, b.pdf again, or remove them: not all of it was up.");
});

it("mentions the file limit only when full", () => {
  const files = Array.from({ length: 20 }, () => file("ready"));
  expect(attachNote(files.slice(1), false)).toBeUndefined();
  expect(attachNote(files, false)).toBe("20 files is the most.");
});
