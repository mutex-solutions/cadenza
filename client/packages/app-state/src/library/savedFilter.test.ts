import { describe, expect, it } from "vitest";
import { libItem, yourItem } from "../test/library.ts";
import { filterSaved } from "./savedFilter.ts";
import { EMPTY_FILTER, type LibraryFilter } from "./sourceFilter.ts";

const items = [
  libItem("refunds", { title: "Refunds: the plan", needs_you: true, starred: true }),
  libItem("other", { title: "Checkout", machine: "build-box", machine_id: "m2", agent: "codex", repo: "https://x/acme/api.git" }),
  libItem("ok", { title: "Done", status: "approved", public: true, access: { mode: "level", grants: 0 } }),
  yourItem("mine", { title: "My notes", access: { mode: "creator", grants: 1 } }),
  libItem("sent", { title: "From Ana", author: "shared", groups: { client: "shared", author: "shared" } }),
];

describe("filterSaved", () => {
  it.each<[string, Partial<LibraryFilter>, string[]]>([
    ["nothing set keeps every row", {}, ["refunds", "other", "ok", "mine", "sent"]],
    ["needs you", { need: true }, ["refunds"]],
    ["starred", { star: true }, ["refunds"]],
    ["yours", { who: "yours" }, ["mine"]],
    ["from agents", { who: "agents" }, ["refunds", "other", "ok"]],
    ["shared with you", { who: "shared" }, ["sent"]],
    ["one machine", { where: { source: "home", machine: "m2" } }, ["other"]],
    ["public", { also: ["public"] }, ["ok"]],
    ["readable by agents", { also: ["readable"] }, ["mine"]],
    ["approved", { also: ["approved"] }, ["ok"]],
    ["archived", { also: ["archived"] }, []],
    ["the start of a title's word", { q: "REF pl" }, ["refunds"]],
    ["not the middle of one", { q: "funds" }, []],
    ["part of a machine, agent or repo name", { q: "box dex api" }, ["other"]],
    ["filters together", { q: "refunds", who: "yours" }, []],
  ])("%s", (_, f, want) => {
    expect(filterSaved(items, { ...EMPTY_FILTER, ...f }).map((i) => i.id)).toEqual(want);
  });
});
