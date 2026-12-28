import { describe, expect, it } from "vitest";
import { describeSpot, postParts } from "../artifact/spots.ts";
import { ApiError } from "@cadenza/app-transport";
import { blockName, entryName, groupName, namesakes, pageProblem, partName, plainName, typeName } from "./words.ts";

describe("the words of templates", () => {
  it("reads a name in code as words", () => {
    expect(plainName("ui-change")).toBe("UI change");
    expect(plainName("week_of")).toBe("Week of");
    expect(plainName("build")).toBe("Build");
    expect(blockName("metrics")).toBe("Key numbers");
    expect(entryName({ kind: "template", name: "web-page" })).toBe("Web page");
    expect(entryName({ kind: "template", name: "compare" })).toBe("Compare");
  });
  it("says why a page can't be shown, never in the words for agents", () => {
    const invalid = new ApiError("invalid", 'slot "value" needs field "file"', 400, 'pass {"file": {"sha256": "<hex>"}}');
    expect(pageProblem(invalid)).toBe("This page can't be shown yet. Check what you filled in.");
    expect(pageProblem(new ApiError("offline", "Can't reach the Cadenza server.", 0))).toBe("Can't reach the Cadenza server.");
  });
  it("says what goes into a field", () => {
    expect(["text", "long", "list", "weekly-numbers"].map((t) => typeName(t))).toEqual(["Text", "Long text", "List", "Weekly numbers"]);
  });
  it("calls a template, a block and a part by the title somebody gave it", () => {
    expect(entryName({ kind: "template", name: "bao-cao-tuan", title: "Báo cáo tuần" })).toBe("Báo cáo tuần");
    expect(entryName({ kind: "block", name: "the-tuan", title: "Thẻ tuần" })).toBe("Thẻ tuần");
    expect(typeName("the-tuan", { "the-tuan": "Thẻ tuần" })).toBe("Thẻ tuần");
    expect(typeName("constructor", {})).toBe("Constructor");
    const value = { file: { block: { name: "the-tuan", title: "Thẻ tuần" } } };
    expect(partName({ name: "added_1", block: "webpage", value })).toBe("Thẻ tuần");
  });
  it("finds those that read the same", () => {
    const entry = (name: string, title?: string, kind = "template") => ({
      kind,
      name,
      title,
      version: 1,
      group: "yours",
      source: "agent",
      use_for: "",
    });
    const all = [entry("a", "Báo cáo"), entry("b", "báo cáo".normalize("NFD")), entry("c", "Báo cáo", "block"), entry("d")];
    expect([...namesakes(all)].map((e) => e.name)).toEqual(["a", "b"]);
  });
  it("names the groups, also one a newer server adds", () => {
    expect(groupName("reports")).toBe("Built in · for reports");
    expect(groupName("for-school")).toBe("For school");
  });
  it("calls a part somebody added as the block in it", () => {
    const own = { file: { block: { name: "weekly-numbers", version: 1, data: {} } } };
    expect(partName({ name: "added_1", block: "webpage", value: own })).toBe("Weekly numbers");
    expect(partName({ name: "added_2", block: "table" })).toBe("Table");
    expect(partName({ name: "added_1", label: "This week", block: "table" })).toBe("This week");
    expect(partName({ name: "block", block: "webpage", value: own })).toBe("Weekly numbers");
    expect(partName({ name: "value", block: "checklist" })).toBe("Checklist");
    expect(partName({ name: "summary", block: "text" })).toBe("summary");
  });
  it("names an added part the same where comments and requests for changes point", () => {
    const slots = [{ name: "added_1", block: "webpage", value: { file: { block: { name: "weekly-numbers" } } } }];
    expect(postParts({ attachments: [{ index: 0, data: { slots } }] }).map((p) => p.label)).toEqual(["Weekly numbers"]);
  });
  it("tells two added parts of one kind apart without the server's names, also when the part is gone", () => {
    const slots = [1, 2].map((n) => ({ name: `added_${n}`, block: "checklist", value: [] }));
    const post = { attachments: [{ index: 0, data: { slots } }] };
    expect(postParts(post).map((p) => p.label)).toEqual(["Checklist (1)", "Checklist (2)"]);
    expect(describeSpot({ attachment: 0, block: "added_2" }, post)).toBe("Checklist (2)");
    expect(describeSpot({ attachment: 0, block: "added_3", line: 2 }, post)).toBe("line 2 of a block");
  });
});
