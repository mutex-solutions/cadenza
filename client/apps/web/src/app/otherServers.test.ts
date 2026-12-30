// Changing the home server is not a sign-out from the browser or a change of person at another source.
import { afterEach, expect, it, vi } from "vitest";
import { LIST_KEY } from "../features/sources/sourcesKept.ts";
import { enterAccount } from "./account.ts";
import { forgetDeletedAccount } from "./forgetAccount.ts";
import { makeServices } from "./test/helpers.tsx";
import { keptNow, onWrites, roomAgain, roomFor } from "./test/storageRoom.ts";
import { enterSource, words } from "./unsentStore.ts";
import { HOME, servers } from "./unsentWords.ts";

const list = ["Clinic", "Studio"].map((name) => {
  const id = `${name.toLowerCase()}.example`;
  return { name, id, url: `https://${id}`, addedAt: 1 };
});
const saved = JSON.stringify(list);
const page = () => {
  const { services } = makeServices({});
  services.sources.setEnabled(true);
  return services;
};
async function before(ids = false) {
  localStorage.setItem(LIST_KEY, saved);
  await enterAccount(page(), "ana", "first");
  for (const { id, name } of list) {
    enterSource(id, "sam", ids ? name : undefined);
    words.keep(id, "note", "one", JSON.stringify({ name }));
    words.keep(id, "answer", "two", JSON.stringify({ name }));
  }
}
function stillListed() {
  expect(localStorage.getItem(LIST_KEY)).toBe(saved);
  expect(
    page()
      .sources.getState()
      .sources.map(({ source, status }) => [source, status]),
  ).toEqual(list.map((s) => [s, "signed-out"]));
  for (const { id, name } of list) {
    expect(words.read(id, "note", "one")).toBe(JSON.stringify({ name }));
    expect(words.read(id, "answer", "two")).toBe(JSON.stringify({ name }));
  }
}
afterEach(() => {
  vi.unstubAllGlobals();
  servers.clear();
});

it.each([false, true])("keeps both sources through a replacement and return (recorded source ids: %s)", async (ids) => {
  await before(ids);
  await enterAccount(page(), "ana", "other");
  stillListed();
  await enterAccount(page(), "ana", "first");
  stillListed();
  enterSource("clinic.example", "ben", "Clinic");
  expect(words.all("clinic.example", "note")).toEqual([]);
  expect(words.all("clinic.example", "answer")).toEqual([]);
  enterSource("studio.example", "sam", "Studio");
  expect(words.all("studio.example", "note")).toHaveLength(1);
});

it("keeps the other sources for a differently named replacement but not a change of person there", async () => {
  await before();
  words.keep(HOME, "note", "one", "{}");
  await enterAccount(page(), "ben", "other");
  stillListed();
  expect(words.all(HOME, "note")).toEqual([]);
  await enterAccount(page(), "ben", "other");
  stillListed();
  await enterAccount(page(), "cal", "other");
  expect(localStorage.getItem(LIST_KEY)).toBeNull();
  expect(words.sources()).toEqual([]);
});

it.each(["full", "writes refused"])("never removes the list to make a copy: %s", async (failure) => {
  await before();
  if (failure === "full") roomFor(keptNow() - 300);
  else
    onWrites((_, value) => {
      if (value !== null) throw new DOMException("full", "QuotaExceededError");
    });
  await enterAccount(page(), "ana", "other");
  roomAgain();
  stillListed();
  await enterAccount(page(), "ana", "other");
  stillListed();
  await forgetDeletedAccount(page());
  expect(localStorage.getItem(LIST_KEY)).toBeNull();
  expect(words.sources()).toEqual([]);
});

it("does not hand the list to a different home while the browser refuses to clear the former owner", async () => {
  await before();
  onWrites((key) => {
    if (key === "cadenza.source-account") throw new DOMException("blocked", "InvalidStateError");
  });
  await expect(enterAccount(page(), "ben", "other")).rejects.toThrow();
  roomAgain();
  stillListed();
  await enterAccount(page(), "ben", "other");
  stillListed();
});
