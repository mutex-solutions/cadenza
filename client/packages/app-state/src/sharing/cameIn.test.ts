import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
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

async function hear(people: SharedWith[], events: ChangeEvent[], source = "") {
  const call = vi.fn(async (name: string) => (name === "sharing" ? { role: "owner", people } : { thread: { title: "Offer" } }));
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
