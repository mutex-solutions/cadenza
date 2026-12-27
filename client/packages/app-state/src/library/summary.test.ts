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
