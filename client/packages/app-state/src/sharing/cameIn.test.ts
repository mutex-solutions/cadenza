import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { hearServer, type Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent, SharedWith } from "@cadenza/app-transport/api";
import { comingIn, mentionsChanged } from "./cameIn.ts";
import { GATHER_MS, type Arrival } from "./received.ts";

const NOW = 1_000_000_000;
beforeEach(() => void vi.useFakeTimers({ now: NOW }));
afterEach(() => void vi.useRealTimers());

const someone = (id: string, x: Partial<SharedWith> = {}): SharedWith => ({
  person: { id, handle: id, name: id === "khoa" ? "Khoa" : "", server: "c.test" },
  role: "view",
  state: "in",
  at: NOW,
  ...x,
});
const event = (ref: string, x: Partial<ChangeEvent> = {}): ChangeEvent => ({
  seq: 1,
  kind: "sharing.changed",
  thread: "t1",
  ref,
  at: NOW,
  ...x,
});

async function hear(people: SharedWith[], events: ChangeEvent[], source = "", lines: object[] = [], title = "Offer") {
  const answers: Record<string, unknown> = {
    sharing: { role: "owner", owner: { id: "lan" }, people },
    trace: { lines },
    "share-person-set": {},
  };
  const call = vi.fn(async (name: string, _: object) => answers[name] ?? { thread: { title } });
  const said: Arrival[] = [];
  const on = comingIn(
    { call } as unknown as Client,
    (a) => said.push(a),
    () => source,
  );
  events.forEach(on);
  await vi.advanceTimersByTimeAsync(GATHER_MS);
  return { call, said };
}

it("tells the owner who can open what, with the artifact to open", async () => {
  const { said } = await hear([someone("khoa")], [event("khoa"), event("khoa")]);
  expect(said).toEqual([{ text: "Khoa joined “Offer”", artifact: "t1", title: "Offer" }]);
  expect((await hear([someone("bao")], [event("bao")], "Mutex")).said[0]?.text).toBe("@bao joined “Offer” on Mutex");
});

it("makes one message of several people", async () => {
  const { said, call } = await hear([someone("khoa"), someone("bao")], [event("khoa"), event("bao")]);
  expect(said.map((a) => a.text)).toEqual(["2 people joined “Offer”"]);
  expect(call).toHaveBeenCalledTimes(2);
  expect(call).toHaveBeenCalledWith("thread-view", { params: { id: "t1" }, query: { view: "summary" } });
});

it.each([
  ["left", [], event("khoa")],
  ["was in before: another change of theirs", [someone("khoa", { at: NOW - 5 })], event("khoa")],
  ["is only invited", [someone("khoa", { state: "invited" })], event("khoa")],
  ["can't open it", [someone("khoa", { closed: true })], event("khoa")],
  ["is none: a link changed", [someone("khoa")], event("l_1")],
  ["came long ago", [someone("khoa", { at: NOW - 7_200_000 })], event("khoa", { at: NOW - 7_200_000 })],
])("says nothing when the person %s", async (_, people, e) => {
  expect((await hear(people, [e])).said).toEqual([]);
});

it("keeps the removal action when an automatic acceptance arrives with the mention", async () => {
  const mention = event("mention-shared:khoa");
  const { said } = await hear([someone("khoa")], [mention, event("khoa"), mention], "Home");
  expect(said).toEqual([
    { text: "Your agent shared “Offer” with Khoa on Home", artifact: "t1", title: "Offer", mention: { id: "khoa", action: "Remove" } },
  ]);
});

const byName = (id: string, x: object = {}) => ({
  action: "mention_shared",
  by_kind: "person",
  person: { id: "lan" },
  subject_id: id,
  at: NOW,
  ...x,
});

it("tells you that your own @name in a text invited somebody, and Undo takes it back", async () => {
  const { said, call } = await hear([someone("khoa", { state: "invited" })], [event("t1")], "Home", [byName("khoa")]);
  expect(said.map((a) => a.text)).toEqual(["Invited Khoa to “Offer” on Home"]);
  expect(await said[0]?.undo?.()).toBe("Invitation revoked");
  expect(call).toHaveBeenLastCalledWith("share-person-set", { params: { id: "t1", person: "khoa" }, body: { removed: true } });
});

it("says it once of somebody who always accepts from you, and once for several names", async () => {
  const always = await hear([someone("khoa")], [event("t1"), event("khoa")], "", [byName("khoa")]);
  expect(always.said.map((a) => a.text)).toEqual(["Shared “Offer” with Khoa"]);
  const people = [someone("khoa", { state: "invited" }), someone("bao", { state: "invited", at: NOW + 3 })];
  const lines = [byName("khoa"), byName("bao", { at: NOW + 3 })];
  const two = await hear(people, [event("t1"), event("t1", { at: NOW + 3 })], "", lines);
  expect(two.said.map((a) => a.text)).toEqual(["Invited 2 people to “Offer”"]);
  expect(await two.said[0]?.undo?.()).toBe("Removed 2 people");
  expect(two.call.mock.calls.filter(([name]) => name === "share-person-set")).toHaveLength(2);
});

it.each([
  ["you invited them in Share", [{ ...byName("khoa"), action: "person_invited" }]],
  ["somebody else wrote the name", [byName("khoa", { person: { id: "bao" } })]],
  ["it was another time", [byName("khoa", { at: NOW - 9 })]],
])("says nothing of an invitation when %s", async (_, lines) => {
  expect((await hear([someone("khoa", { state: "invited" })], [event("t1")], "", lines)).said).toEqual([]);
});

it("only rechecks another artifact for the person an agent asked about", () => {
  const q = {
    person: { id: "mai", handle: "mai", name: "Mai", server: "test" },
    by_kind: "agent",
    by_id: "s",
    place: "p",
    excerpt: "@mai",
  };
  const shared = event("mention-shared:mai");
  expect(mentionsChanged(shared, "t2", [q])).toBe(true);
  expect(mentionsChanged(shared, "t2", [{ ...q, by_kind: "person" }])).toBe(false);
  expect(mentionsChanged(event("mention-shared:lan"), "t2", [q])).toBe(false);
});

it("shortens a title of flags after a whole one", async () => {
  const { said } = await hear([someone("khoa")], [event("mention-shared:khoa")], "Home", [], "🇻🇳".repeat(41));
  expect(said[0]?.text).toBe(`Your agent shared “${"🇻🇳".repeat(40)}…” with Khoa on Home`);
});

it("shortens a long title at a word, never the person or the source", async () => {
  const title = "Kế hoạch ra mắt trang thanh toán mùa xuân 2027: bản nháp thứ ba cho cả nhóm";
  const { said } = await hear([someone("khoa")], [event("mention-shared:khoa")], "Home", [], title);
  expect(said[0]).toMatchObject({ text: "Your agent shared “Kế hoạch ra mắt trang thanh toán mùa…” with Khoa on Home", title });
});

it("tells of a new arrival when the device is two hours ahead of the server", async () => {
  const at = NOW - 7_200_000;
  const clock = (ms: number) => hearServer("home", { headers: new Headers({ Date: new Date(ms).toUTCString() }) });
  clock(at);
  try {
    const { said } = await hear([someone("khoa", { at })], [event("khoa", { at })]);
    expect(said[0]?.text).toBe("Khoa joined “Offer”");
  } finally {
    clock(NOW);
  }
});
