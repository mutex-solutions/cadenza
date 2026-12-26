import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { artifactsBody, artifactsText, attachable, attachArtifactWords, keptArtifacts } from "./attachArtifacts.ts";

const long = { handle: "long", name: "Long" };
const row = (id: string, extra: Partial<LibraryItem> = {}) =>
  ({ id, title: `T ${id}`, kind: "canvas", author: "you", ...extra }) as LibraryItem;
const theirs = (id: string, handle = "long", extra: Partial<LibraryItem> = {}) =>
  row(id, { role: "view", from: { handle, name: handle, server: "" } as unknown as LibraryItem["from"], ...extra });
const asked = (items: LibraryItem[]) => {
  const call = vi.fn(async () => ({ items }));
  return { call, client: { call } as unknown as Pick<Client, "call"> };
};

describe("what can be attached", () => {
  const rows = [
    row("t1"),
    row("mine"),
    row("file", { kind: "upload" }),
    row("work", { kind: "post", author: "agents" }),
    row("off", { unpublished: true }),
    row("copy", { author: "shared" }),
    theirs("price"),
    theirs("plan", "long", { kind: "post" }),
    theirs("other", "hoa"),
  ];

  it("is your own notes and uploads on yours, without the one you are in", async () => {
    const { client, call } = asked(rows);
    expect((await attachable(client, "t1", "")).map((a) => a.id)).toEqual(["mine", "file"]);
    expect(call).toHaveBeenCalledWith("library", { query: { limit: 100, who: "yours" } });
  });

  it("is only that owner's on somebody else's, never your own", async () => {
    const { client, call } = asked(rows);
    expect(await attachable(client, "t1", " pri ", long)).toEqual([{ id: "price", title: "T price", kind: "canvas" }]);
    expect(call).toHaveBeenCalledWith("library", { query: { limit: 100, who: "shared", q: "pri", originals: true } });
  });
});

it("looks beyond a page of other people's shares before saying there is nothing", async () => {
  const call = vi.fn(async (_: string, o: { query: { cursor?: string } }) =>
    o.query.cursor === "next" ? { items: [theirs("plan")] } : { items: [theirs("other", "hoa")], next: "next" },
  );
  const client = { call } as unknown as Pick<Client, "call">;
  expect(await attachable(client, "t1", "", long)).toEqual([{ id: "plan", title: "T plan", kind: "canvas" }]);
});

it("finds your note behind a hundred newer artifacts of agents", async () => {
  const all = [...Array.from({ length: 120 }, (_, i) => row(`work${i}`, { kind: "post", author: "agents" })), row("mine")];
  // As the server answers: one page, of whose it was asked for.
  const call = vi.fn(async (_: string, o: { query: { limit: number; who?: string } }) => {
    const items = all.filter((it) => o.query.who !== "yours" || it.author === "you");
    return { items: items.slice(0, o.query.limit), next: items.length > o.query.limit ? "more" : "" };
  });
  const client = { call } as unknown as Pick<Client, "call">;
  expect((await attachable(client, "t1", "")).map((a) => a.id)).toEqual(["mine"]);
});

describe("the artifacts kept with some words", () => {
  const list = [
    { id: "a", title: "Price list" },
    { id: "b", title: "" },
  ];
  it("come back as they were, and go by their ids", () => {
    const words = { artifacts: artifactsText(list) };
    expect(keptArtifacts(words)).toEqual(list);
    expect(artifactsBody(words)).toEqual({ artifacts: ["a", "b"] });
    expect(artifactsText([])).toBeUndefined();
    expect(artifactsBody({})).toEqual({});
  });
  it("are none where the text is not one of ours", () => {
    for (const artifacts of ["{", "{}", '[1,null,{"id":"a"}]']) expect(keptArtifacts({ artifacts })).toEqual([]);
  });
  it("are named in what agents may read from then on", () => {
    expect(attachArtifactWords.reads(list.slice(0, 1), "that computer", true)).toBe(
      "Every agent on that computer can read Price list from now on.",
    );
    expect(attachArtifactWords.reads(list, "that computer")).toBe("Every agent on that computer can read these 2 artifacts from now on.");
  });

  it("warn once about the receiving computer without repeating the titles", () => {
    expect(attachArtifactWords.reads(list.slice(0, 1), "vm-03")).toBe("Every agent on vm-03 can read this artifact from now on.");
    expect(attachArtifactWords.reads(list)).toBe("Every agent on the receiving agent's computer can read these 2 artifacts from now on.");
  });
});
