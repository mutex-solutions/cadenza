// Changing the home server is not a sign-out from the browser or a change of person at another source, when the same person
// surely signs in there. Anybody else starts with nothing of theirs.
import { afterEach, expect, it, vi } from "vitest";
import { LIST_KEY, OWED_KEY } from "../features/sources/sourcesKept.ts";
import { enterAccount } from "./account.ts";
import { forgetDeletedAccount } from "./forgetAccount.ts";
import { ACCOUNT_KEY, PERSON_KEY } from "./kept.ts";
import { makeServices } from "./test/helpers.tsx";
import { keptNow, onWrites, roomAgain, roomFor } from "./test/storageRoom.ts";
import { enterSource, words } from "./unsentStore.ts";
import { HOME, markOf, servers, signInAt } from "./unsentWords.ts";
import { lostHere } from "./useAskSignOut.tsx";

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
/** A person as the server describes them: on a Local server, and with an address that is confirmed. */
const LOCAL = { mode: "local", email: "" };
const at = (email: string, mode = "public") => ({ mode, email });
const ANA = at("ana@example.com");

async function before(ids = false, me = LOCAL) {
  localStorage.setItem(LIST_KEY, saved);
  await enterAccount(page(), "ana", "first", me);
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
/** Nothing of the person before: no list, no words for any server, no sign-out still to tell a server of, no sync. */
function startsClean() {
  expect(localStorage.getItem(LIST_KEY)).toBeNull();
  expect(page().sources.getState().sources).toEqual([]);
  expect(words.sources()).toEqual([]);
  expect(Object.keys(localStorage).filter((k) => k.startsWith("cadenza.unsent/"))).toEqual([]);
  expect(lostHere("Signing out")).toBe("");
  expect(localStorage.getItem(OWED_KEY)).toBeNull();
  expect(localStorage.getItem("cadenza.settings-sync")).toBeNull();
}
afterEach(() => {
  vi.unstubAllGlobals();
  servers.clear();
});

it.each([false, true])("keeps both sources through a replacement and return (recorded source ids: %s)", async (ids) => {
  await before(ids);
  await enterAccount(page(), "ana", "other", LOCAL);
  stillListed();
  await enterAccount(page(), "ana", "first", LOCAL);
  stillListed();
  enterSource("clinic.example", "ben", "Clinic");
  expect(words.all("clinic.example", "note")).toEqual([]);
  expect(words.all("clinic.example", "answer")).toEqual([]);
  enterSource("studio.example", "sam", "Studio");
  expect(words.all("studio.example", "note")).toHaveLength(1);
});

it("keeps the other sources for the same address under another account name but not a change of person there", async () => {
  await before(false, ANA);
  words.keep(HOME, "note", "one", "{}");
  await enterAccount(page(), "ben", "other", ANA);
  stillListed();
  expect(words.all(HOME, "note")).toEqual([]);
  await enterAccount(page(), "ben", "other", ANA);
  stillListed();
  await enterAccount(page(), "cal", "other", at("cal@example.com"));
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
  await enterAccount(page(), "ana", "other", LOCAL);
  roomAgain();
  stillListed();
  await enterAccount(page(), "ana", "other", LOCAL);
  stillListed();
  await forgetDeletedAccount(page());
  expect(localStorage.getItem(LIST_KEY)).toBeNull();
  expect(words.sources()).toEqual([]);
});

it("does not hand the list to a different home while the browser refuses to clear the former owner", async () => {
  await before(false, ANA);
  onWrites((key) => {
    if (key === "cadenza.source-account") throw new DOMException("blocked", "InvalidStateError");
  });
  await expect(enterAccount(page(), "ben", "other", ANA)).rejects.toThrow();
  roomAgain();
  stillListed();
  await enterAccount(page(), "ben", "other", ANA);
  stillListed();
});

/** Who was there before and who is now. The first account of every server has the same name. */
const people = [
  ["another confirmed address", ANA, at("ben@example.com")],
  ["no address now", ANA, at("")],
  ["no address before", at(""), ANA],
  ["no address at either", at(""), at("")],
  ["Local, then Public", LOCAL, at("")],
  ["Local, then Public with an address", LOCAL, ANA],
  ["Public, then Local", at(""), LOCAL],
  ["a server that doesn't say", LOCAL, undefined],
] as const;
it.each(people)("starts clean at a new server unless it is surely the same person: %s", async (_, was, now) => {
  await before(true, was);
  words.keep(HOME, "note", "one", "{}");
  localStorage.setItem(OWED_KEY, JSON.stringify([{ url: list[0]?.url, refresh: "r", since: Date.now() }]));
  localStorage.setItem("cadenza.settings-sync", "{}");
  await enterAccount(page(), "ana", "other", now);
  startsClean();
});

it("keeps the list and the words for the same confirmed address, however it is written, also away from Local", async () => {
  await before(false, at("Ana@Example.com", "local"));
  words.keep(HOME, "note", "one", "{}");
  await enterAccount(page(), "o_2", "other", ANA);
  stillListed();
  expect(words.all(HOME, "note")).toEqual([]);
  // What waits for the first server is there again with it.
  await enterAccount(page(), "ana", "first", ANA);
  stillListed();
  expect(words.all(HOME, "note")).toHaveLength(1);
});

it("starts clean when this browser didn't keep who it was, or kept it of another sign-in", async () => {
  await before(false, ANA);
  localStorage.removeItem(PERSON_KEY);
  await enterAccount(page(), "ana", "other", ANA);
  startsClean();
  // A version that doesn't know the address let somebody in at another server since.
  await before(false, ANA);
  localStorage.setItem("cadenza.server/home", "first third");
  servers.clear();
  await enterAccount(page(), "ana", "fourth", ANA);
  startsClean();
  await before(false, ANA);
  localStorage.setItem(ACCOUNT_KEY, "o_2");
  await enterAccount(page(), "o_2", "fifth", ANA);
  startsClean();
});

it.each([LOCAL, ANA, at("")])("keeps the list and the words on a Local server when nothing was kept of who it was: %o", async (was) => {
  await before(true, was);
  words.keep(HOME, "note", "one", "{}");
  localStorage.removeItem(PERSON_KEY);
  await enterAccount(page(), "ana", "other", LOCAL);
  stillListed();
  expect(words.all(HOME, "note")).toEqual([]);
  // Known from now on.
  await enterAccount(page(), "ana", "third", ANA);
  startsClean();
});

it.each([ANA, at(""), undefined])("starts clean elsewhere when nothing was kept of who it was: %o", async (now) => {
  await before(true);
  localStorage.removeItem(PERSON_KEY);
  await enterAccount(page(), "ana", "other", now);
  startsClean();
});

it.each([
  ["unreadable", "{"],
  ["empty", ""],
  ["not a list", "null"],
  ["of another account", JSON.stringify(["ben", "first", "local", ""])],
  ["of another server", JSON.stringify(["ana", "third", "local", ""])],
])("starts clean on a Local server when what was kept of who it was is %s", async (_, entry) => {
  await before(true);
  localStorage.setItem(PERSON_KEY, entry);
  await enterAccount(page(), "ana", "other", LOCAL);
  startsClean();
});

it("still starts clean on a Local server when forgetting the person before took two tries", async () => {
  await before(true, ANA);
  onWrites((key) => {
    if (key === LIST_KEY) throw new DOMException("blocked", "InvalidStateError");
  });
  const first = page();
  first.sync.clear = () => Promise.reject(new Error("blocked"));
  await expect(enterAccount(first, "ana", "other", LOCAL)).rejects.toThrow("blocked");
  expect(localStorage.getItem(LIST_KEY)).toBe(saved);
  roomAgain();
  await enterAccount(page(), "ana", "other", LOCAL);
  startsClean();
});

it("goes by the address of the last sign-in, and forgets it with the account", async () => {
  await before(false, ANA);
  await enterAccount(page(), "ana", "first", at("new@example.com"));
  await enterAccount(page(), "ana", "other", ANA);
  startsClean();
  expect(Object.values(localStorage).join()).not.toContain("new@example.com");
  expect(localStorage.getItem(PERSON_KEY)).toContain("ana@example.com");
  await forgetDeletedAccount(page());
  expect(localStorage.getItem(PERSON_KEY)).toBeNull();
});

it("shows nobody what a tab of the first person still writes", async () => {
  await before(false, ANA);
  const marks = list.map(({ id }) => [id, signInAt(markOf(id))] as const);
  await enterAccount(page(), "ana", "other", at("ben@example.com"));
  for (const [id, by] of marks) expect(words.keep(id, "answer", "late", "{}", by)).toBe(false);
  expect(Object.keys(localStorage).filter((k) => k.endsWith("/late"))).toEqual([]);
  for (const { id } of list) expect(words.all(id, "answer")).toEqual([]);
  expect(lostHere("Signing out")).toBe("");
});
