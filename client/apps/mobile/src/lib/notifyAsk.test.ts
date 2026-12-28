import { describe, expect, it, vi } from "vitest";
import { notifyState, pickNotifyCard, type NotifySource, type NotifyState, type Stopped } from "./notifyAsk";
import type { SecureStoreLike } from "./session";
import { createSourceStore, devicesOf, type SourceStore } from "./sourceStore";

const source = (id: string, o: Partial<NotifySource> = {}): NotifySource => ({
  id,
  record: null,
  answer: null,
  canSend: async () => true,
  fault: async () => null,
  ...o,
});

describe("the library's card about notifications", () => {
  it("asks for the first source that can send, one at a time", async () => {
    const list = [source("mute", { canSend: async () => false }), source("home"), source("work")];
    expect(await pickNotifyCard(list, "refused")).toEqual({ kind: "ask", source: "home" });
  });

  it("never asks where the person said Not now or turned them off, and doesn't bother the server", async () => {
    const canSend = vi.fn(async () => true);
    const list = [
      source("a", { answer: "later", canSend }),
      source("b", { answer: "off", canSend }),
      source("c", { record: "registered", canSend }),
    ];
    expect(await pickNotifyCard(list, false)).toBeNull();
    expect(canSend).not.toHaveBeenCalled();
  });

  it("says once that the system stops them, for every source they are on for", async () => {
    const list = [source("home", { record: "registered" }), source("work", { record: "registered" }), source("new")];
    expect(await pickNotifyCard(list, "refused")).toEqual({ kind: "blocked", sources: ["home", "work"] });
    const told = list.map((s) => (s.record ? { ...s, answer: "told" as const } : s));
    expect(await pickNotifyCard(told, "refused")).toBeNull();
  });
});

describe("the library's row about notifications that broke", () => {
  it("says why a source that should send still doesn't, before asking about another", async () => {
    const list = [source("new"), source("home", { record: "wanted", fault: async () => "disconnected" })];
    expect(await pickNotifyCard(list, false)).toEqual({ kind: "fault", source: "home", fault: "disconnected" });
    expect(await pickNotifyCard([source("home", { record: "wanted" })], false)).toBeNull();
  });
});

function memStore(): SecureStoreLike {
  const kept = new Map<string, string>();
  return {
    getItemAsync: async (k) => kept.get(k) ?? null,
    setItemAsync: async (k, v) => void kept.set(k, v),
    deleteItemAsync: async (k) => void kept.delete(k),
  };
}

const answer = async (store: SourceStore, id: string) => (await store.notifyKept(id)).answer;

describe("each state of a server on this phone", () => {
  type Step = (store: SourceStore) => Promise<unknown>;
  const on: Step = (s) => devicesOf(s, "a").set({ deviceId: "d1" });
  const off: Step = (s) => devicesOf(s, "a").clear();
  const signOut: Step = (s) => s.signOut("a");
  const ended: Step = (s) => s.signOut("a", true);
  const signIn =
    (who: string): Step =>
    (s) =>
      s.signedInAs("a", who, true);
  const later: Step = (s) => s.setNotifyAnswer("a", "later");
  const told: Step = (s) => s.setNotifyAnswer("a", "told");
  const lost: Step = (s) => devicesOf(s, "a").forget();
  const no = { blocked: false as Stopped, sends: true };

  it.each<[string, Step[], { blocked: Stopped; sends: boolean }, NotifyState, "ask" | "blocked" | undefined]>([
    ["never asked", [], no, "never", "ask"],
    ["never asked, and the server can't send", [], { ...no, sends: false }, "never", undefined],
    ["never asked, and the phone blocks them", [], { ...no, blocked: "refused" }, "never", "ask"],
    ["on", [on], no, "on", undefined],
    ["on, and the server can't send now", [on], { ...no, sends: false }, "on", undefined],
    ["on, but the phone blocks them", [on], { ...no, blocked: "refused" }, "blocked", "blocked"],
    ["on, but nobody was asked on this phone, as after installing again", [on], { ...no, blocked: "untouched" }, "never", "ask"],
    ["on, blocked, and they know", [on, told], { ...no, blocked: "refused" }, "blocked", undefined],
    ["Not now", [later], no, "later", undefined],
    ["Not now, signed out and in", [later, signOut, signIn("ana")], no, "later", undefined],
    ["turned off here, or removed on another device", [on, off], no, "off", undefined],
    ["turned off, and the phone blocks them", [on, off], { ...no, blocked: "refused" }, "off", undefined],
    ["signed out while on, and back", [on, signOut, signIn("ana")], no, "back", undefined],
    ["sign-in ended while on, and back", [on, ended, signIn("ana")], no, "back", undefined],
    ["back, but the phone blocks them", [on, ended, signIn("ana")], { ...no, blocked: "refused" }, "blocked", "blocked"],
    ["signed in once more without signing out", [on, signIn("ana")], no, "on", undefined],
    ["signed out while off, and back", [on, off, signOut, signIn("ana")], no, "off", undefined],
    ["on again after off", [on, off, on], no, "on", undefined],
    ["dropped by the server, nobody knows why", [on, lost], no, "never", "ask"],
    ["dropped, after they knew that the phone blocks them", [on, told, lost], no, "never", "ask"],
    ["another person after on", [on, signOut, signIn("ben")], no, "never", "ask"],
    ["another person after off", [on, off, signOut, signIn("ben")], no, "never", "ask"],
    ["another person after Not now", [later, signIn("ben")], no, "never", "ask"],
  ])("%s", async (_name, steps, { blocked, sends }, state, card) => {
    const store = createSourceStore(memStore());
    await store.signedInAs("a", "ana", false);
    for (const step of steps) await step(store);
    const kept = await store.notifyKept("a");
    expect(notifyState(kept, blocked)).toBe(state);
    expect((await pickNotifyCard([source("a", { ...kept, canSend: async () => sends })], blocked))?.kind).toBe(card);
  });

  it.each(["set", "clear", "forget"] as const)("a %s that ends after the sign-out says nothing about the next person", async (late) => {
    const store = createSourceStore(memStore());
    await store.signedInAs("a", "ana", false);
    const devices = devicesOf(store, "a");
    await store.signOut("a");
    await store.signedInAs("a", "ben", true);
    await (late === "set" ? devices.set({ deviceId: "d1" }) : devices[late]());
    expect(await store.notifyKept("a")).toEqual({ record: null, answer: null });
  });

  it("a registration that ends after the sign-out doesn't take the place of what is kept for the same person", async () => {
    const store = createSourceStore(memStore());
    await store.signedInAs("a", "ana", false);
    await on(store);
    const devices = devicesOf(store, "a");
    await store.signOut("a", true);
    await devices.set({ deviceId: "d2" });
    expect(await store.wantsDevice("a")).toBe(true);
  });

  it("a registration of an earlier sign-in is known as one", async () => {
    const store = createSourceStore(memStore());
    await store.signedInAs("a", "ana", false);
    await on(store);
    await store.signedInAs("a", "ana", true);
    expect(await store.getDevice("a")).toEqual({ deviceId: "d1", earlier: true });
  });
});

describe("what the phone remembers of the answer", () => {
  it("keeps that the person turned them off, until they turn them on", async () => {
    const store = createSourceStore(memStore());
    const devices = devicesOf(store, "home");
    await devices.set({ deviceId: "d1" });
    await devices.clear();
    expect(await answer(store, "home")).toBe("off");
    await devices.set({ deviceId: "d2" });
    expect(await answer(store, "home")).toBeNull();
  });

  it("doesn't take a sign-out for turning them off, and keeps Not now over it", async () => {
    const store = createSourceStore(memStore());
    await store.setDevice("home", { deviceId: "d1" });
    await store.setNotifyAnswer("work", "later");
    await store.signOut("home");
    await store.signOut("work");
    expect(await store.getDevice("home")).toBeNull();
    expect(await answer(store, "home")).toBeNull();
    expect(await answer(store, "work")).toBe("later");
  });

  it("asks somebody else who signs in there", async () => {
    const store = createSourceStore(memStore());
    await store.signedInAs("home", "ana", false);
    await store.setNotifyAnswer("home", "later");
    await store.signedInAs("home", "ana", true);
    expect(await answer(store, "home")).toBe("later");
    await store.signedInAs("home", "ben", true);
    expect(await answer(store, "home")).toBeNull();
  });
});
