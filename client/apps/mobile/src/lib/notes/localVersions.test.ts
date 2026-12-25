import { expect, it } from "vitest";
import { keepVersion } from "./localVersions";
import type { NoteRecord } from "./store";

const note = (body: string, versions: NoteRecord["versions"] = []): NoteRecord => ({
  key: "n1",
  text: { title: "T", body, files: [] },
  updatedAt: 1,
  versions,
});

it("keeps the text as the newest earlier text, once", () => {
  const kept = keepVersion(note("one"), 5);
  expect(kept.versions).toEqual([{ at: 5, text: { title: "T", body: "one", files: [] } }]);
  expect(keepVersion(kept, 6)).toBe(kept);
});

it("keeps the newest 20 and drops the oldest", () => {
  let record = note("0");
  for (let i = 1; i <= 25; i++) record = keepVersion({ ...record, text: { title: "T", body: String(i), files: [] } }, i);
  expect(record.versions).toHaveLength(20);
  expect(record.versions?.[0]?.text.body).toBe("6");
  expect(record.versions?.at(-1)?.text.body).toBe("25");
});
