import { expect, it } from "vitest";
import { attachWords, fileState, sendWithFiles, spokenFiles } from "./attachWords.ts";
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
  ["failed", { why: "The file store is full." }, "Not sent up. The file store is full."],
] as const)("says how far a file is that is %s", (state, more, line) => {
  expect(fileState(file(state, more))).toBe(line);
});

it("says on the send button how many files still go up", () => {
  expect(sendWithFiles("Send", [])).toBe("Send");
  expect(sendWithFiles("Send", [file("ready"), file("failed")])).toBe("Send");
  expect(sendWithFiles("Send", [file("up"), file("ready")])).toBe("Send · 1 file still going up");
  expect(sendWithFiles("Send", [file("up"), file("up")])).toBe("Send · 2 files still going up");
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
