import { describe, expect, it } from "vitest";
import type { LibraryRow } from "@cadenza/app-state";
import { boxName } from "./boxName";

const at = { sourceId: "home" };
const group = (title: string): LibraryRow => ({ ...at, kind: "group", key: title, title, detail: "" });
const session: LibraryRow = {
  ...at,
  kind: "session",
  key: "s",
  agent: "Codex",
  agentId: "codex",
  repo: "api",
  short: "3f",
  when: "2h",
  box: "s:1",
};
const more = (what: "rows" | "sessions"): LibraryRow => ({ ...at, kind: "more", key: what, box: "b", what, more: 5, fewer: false });

describe("boxName", () => {
  it("names the session or the group a line belongs to", () => {
    expect(boxName([group("vm0"), session, more("rows")], 2)).toBe("Codex api");
    expect(boxName([session, group("Yours"), more("rows")], 2)).toBe("Yours");
  });
  it("names the older sessions for the line that shows more of them", () => {
    expect(boxName([group("vm0"), session, more("sessions")], 2)).toBe("Older sessions");
  });
});
