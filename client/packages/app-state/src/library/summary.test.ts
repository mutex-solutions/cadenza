// Looking for a row should not download the artifact's history.
import { expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { fetchRow, leftLibrary } from "./fetchView.ts";

it("checks membership and looks up a row using just the heading", async () => {
  const call = vi.fn(async (name: string) => {
    if (name === "thread-view") return { thread: { title: "Plan", status: "archived" } };
    if (name === "version") return {};
    return { items: [{ id: "a" }] };
  });
  const client = { call } as unknown as Client;
  expect(await leftLibrary(client, ["a"], false)).toEqual(["a"]);
  expect(await fetchRow(client, "a")).toEqual({ id: "a" });
  const read = ["thread-view", { params: { id: "a" }, query: { view: "summary" } }];
  expect(call.mock.calls.filter(([name]) => name === "thread-view")).toEqual([read, read]);
});

it("looks a long title up by its start, up to a whole character", async () => {
  const call = vi.fn(async (name: string, _: { query?: { q?: string } }) =>
    name === "thread-view" ? { thread: { title: `a${"🇻🇳".repeat(150)}` } } : { items: [{ id: "a" }] },
  );
  expect(await fetchRow({ call } as unknown as Client, "a")).toEqual({ id: "a" });
  expect(call.mock.lastCall?.[1].query?.q).toBe(`a${"🇻🇳".repeat(99)}`);
});
