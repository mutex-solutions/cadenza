// What a change on the server does to the screen, once the live connection has told of it.
import { expect, it, vi } from "vitest";
import type { LibraryStore } from "@cadenza/app-state/web";
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { Toaster } from "@cadenza/ui-web";
import { heard } from "./heard.ts";

function setup() {
  const library = { changed: vi.fn(), markSeen: vi.fn() };
  const [arrived, tell, toaster] = [vi.fn(), vi.fn(), new Toaster()];
  const show = vi.spyOn(toaster, "show");
  const own = () => "a_mine";
  const on = heard({} as Client, { library: library as unknown as LibraryStore, own, toaster, arrived, tell });
  return { ...on, library, arrived, tell, show };
}
const event = (kind: string) => ({ kind, at: 5 }) as ChangeEvent;

it("asks for the library again, naming what was written here, and tells whoever listens", () => {
  const t = setup();
  t.onEvent(event("thread.changed"));
  expect(t.library.changed).toHaveBeenCalledExactlyOnceWith("a_mine");
  expect(t.arrived).toHaveBeenCalledOnce();
  expect(t.tell).toHaveBeenCalledOnce();
  expect(t.show).not.toHaveBeenCalled();
});

it("says that a copy was taken back", () => {
  const t = setup();
  t.onEvent(event("copy.taken_back"));
  expect(t.show).toHaveBeenCalledExactlyOnceWith(expect.stringContaining("took back a copy"));
});

it("asks for everything again when some changes may have been missed", () => {
  const t = setup();
  t.onResync();
  expect(t.library.changed).toHaveBeenCalledExactlyOnceWith();
  expect(t.tell).toHaveBeenCalledExactlyOnceWith();
});
