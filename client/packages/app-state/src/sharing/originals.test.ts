import { describe, expect, it, vi } from "vitest";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { LibraryItem, SharedItem } from "@cadenza/app-transport/api";
import { retryDelay } from "../retry.ts";
import { heardFeatures } from "../serverFeatures.ts";
import { libItem } from "../test/library.ts";
import { rowNeed } from "../library/rowkind.ts";
import { rowLabel } from "../library/wording.ts";
import { recentItem } from "../recent/wording.ts";
import {
  answeredLine,
  closedWords,
  givenLine,
  invitationWords,
  leaveOriginal,
  leaveWords,
  needsUpdate,
  sharedOut,
  topLine,
  watchCount,
  watchMembership,
  whoIsIn,
  whose,
} from "./originals.ts";
import { fromLabel, isOriginal, lineParts, peopleLine, wrapLine } from "./theirRow.ts";

const long = { id: "o_long", handle: "long", name: "Long", server: "c.test" };
const item = (x: Partial<SharedItem> = {}): SharedItem => ({
  id: "t1",
  what: "original",
  from: long,
  state: "request",
  kind: "canvas",
  role: "edit",
  created_at: 0,
  updated_at: 0,
  ...x,
});
const row = (x: Partial<LibraryItem> = {}) => ({
  ...libItem("t1", { author: "shared", groups: { client: "shared", author: "shared" }, machine: "", role: "edit" }),
  from: long,
  ...x,
});

describe("what a row says", () => {
  it("names whose artifact it is and what you may do", () => {
    expect(fromLabel(row())).toBe("From Long · can edit");
    expect(fromLabel(row({ role: "view", from: { ...long, name: "" } }))).toBe("From @long · can view");
    expect(fromLabel(row({ role: "a new one" }))).toBe("From Long · can view");
    expect(rowLabel(row(), false, 1_000)).toContain("From Long · can edit");
  });

  it("tells an artifact, a copy and a page apart", () => {
    expect(givenLine(item())).toBe("From Long · can edit");
    expect(givenLine(item({ what: "copy", version: 1 }))).toBe("Copy from Long · version 1");
    expect(givenLine(item({ what: undefined, version: 2 }))).toBe("Copy from Long · version 2");
    expect(givenLine(item({ what: "page" }))).toBe("Public page from Long");
  });

  it("says of a copy that it is one and who sent it, and of your own how many can open it", () => {
    const copy = row({ role: undefined, shared_url: "https://x.test/s/c1" });
    expect(isOriginal(copy)).toBe(false);
    expect(peopleLine(copy)).toBe("Copy from Long");
    expect(rowLabel(copy, false, 1_000)).toContain("Copy from Long");
    expect(peopleLine(libItem("t2", { shared_with: 3 }))).toBe("Shared with 3");
    expect(peopleLine(libItem("t2", { shared_with: 3, invited: 1 }))).toBe("Shared with 3 · 1 invited");
    expect(peopleLine(libItem("t2", { invited: 2 }))).toBe("2 invited");
    expect(peopleLine(libItem("t2"))).toBe("");
    // An older server doesn't say who sent it.
    expect(peopleLine(libItem("c1", { author: "shared" }))).toBe("");
  });

  it("splits after the name, so only the name is shortened", () => {
    expect(lineParts(fromLabel(row()))).toEqual(["From Long", "· can edit"]);
    expect(lineParts(givenLine(item({ what: "copy", version: 12 })))).toEqual(["Copy from Long", "· version 12"]);
    expect(lineParts(fromLabel(row({ from: { ...long, name: "A · can view" } })))).toEqual(["From A · can view", "· can edit"]);
    expect(lineParts("From Long")).toEqual(["From Long", ""]);
    expect(wrapLine(fromLabel(row({ from: { ...long, name: "Mai Tran" } })))).toBe("From Mai Tran\u00a0· can\u00a0edit");
    expect(wrapLine("From Mai Tran")).toBe("From Mai Tran");
  });

  it("knows an artifact itself from a copy and from your own", () => {
    expect(isOriginal(row())).toBe(true);
    expect(isOriginal(libItem("c1", { author: "shared", shared_url: "https://x.test/s/c1" }))).toBe(false);
    expect(isOriginal(libItem("t2"))).toBe(false);
  });

  it("needs you only where you can edit", () => {
    const asks = { open_questions: 1, needs_you: true, agent: "codex" };
    expect(rowNeed(row(asks))?.text).toBe("Codex asks a question");
    expect(rowNeed(row({ ...asks, role: "view" }))).toBeNull();
    expect(rowNeed(row({ needs_you: true }))?.text).toBe("Needs you");
    expect(rowNeed(libItem("c1", { author: "shared", needs_you: true }))?.text).toBe("Wants to share with you");
  });

  it("is found again in Recently viewed, which a copy is by its link", () => {
    const entry = { kind: "artifact", id: "t1", source: "", title: "", openedAt: 0 } as unknown as Parameters<typeof recentItem>[0];
    expect(recentItem(entry, [row()])?.id).toBe("t1");
    expect(recentItem(entry, [libItem("t1", { author: "shared" })])).toBeUndefined();
  });
});

describe("the top line of an opened one", () => {
  it("says whose it is and what you may do", () => {
    expect(topLine({ owner: long, role: "edit" })).toEqual({ whose: "Long's", may: "you can edit" });
    expect(topLine({ owner: { handle: "", name: "Chris" }, role: "view" })).toEqual({ whose: "Chris'", may: "you can view" });
  });

  it("tells an older server apart from a switch left on, and keeps an explicit off", async () => {
    const reply = { role: "view", owner: long, people: [], agents_off: undefined as boolean | undefined };
    const client = { call: vi.fn(async () => reply) } as unknown as Client;
    heardFeatures(client, ["share"]);
    expect((await whoIsIn(client, "t1")).member?.agents).toBeUndefined();
    heardFeatures(client, ["share", "member-agents"]);
    expect((await whoIsIn(client, "t1")).member?.agents).toBe(true);
    reply.agents_off = true;
    expect((await whoIsIn(client, "t1")).member?.agents).toBe(false);
  });

  it("is only for others: the owner has none", async () => {
    const client = (role: string) => ({ call: vi.fn(async () => ({ role, owner: long, people: [] })) }) as unknown as Client;
    expect(await whoIsIn(client("view"), "t1")).toEqual({ member: { role: "view", owner: long, people: [] }, count: 1, answering: "" });
    expect(await whoIsIn(client("owner"), "t1")).toEqual({ count: 1, answering: "" });
  });
});

it("retries a missed sharing check, but not a refusal or a check after leaving the screen", async () => {
  vi.useFakeTimers();
  const call = vi
    .fn()
    .mockRejectedValueOnce(new ApiError("internal", "Down", 503))
    .mockResolvedValueOnce({ role: "view", owner: long, people: [] })
    .mockRejectedValueOnce(new ApiError("not_found", "Gone", 404))
    .mockRejectedValue(new ApiError("offline", "Offline", 0));
  const client = { call } as unknown as Client;
  heardFeatures(client, ["share", "member-agents"]);
  const tell = vi.fn();
  const missed = vi.fn();
  const watch = watchMembership({ client, id: "t1", onChange: () => () => undefined }, tell, missed);
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(missed).toHaveBeenCalledOnce();
    expect(tell).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(retryDelay(0));
    expect(tell).toHaveBeenCalledWith(expect.objectContaining({ member: expect.objectContaining({ agents: true }) }));
    watch.ask();
    await vi.advanceTimersByTimeAsync(retryDelay(1));
    expect(call).toHaveBeenCalledTimes(3);
    watch.ask();
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.getTimerCount()).toBe(1);
    watch.stop();
    expect(vi.getTimerCount()).toBe(0);
  } finally {
    vi.useRealTimers();
  }
});

describe("how many can open it", () => {
  const some = () => [{ state: "in" }, { state: "in" }, { state: "invited" }, { state: "in", closed: true }];
  const server = (features: string[], people: { state: string; closed?: boolean }[] = some()) => {
    const call = vi.fn(async (name: string) => (name === "version" ? { features } : { role: "owner", owner: long, people }));
    return { client: { call } as unknown as Client, call };
  };

  it("counts the owner and who is in, not who is invited or suspended", async () => {
    expect((await whoIsIn(server(["share"]).client, "t1")).count).toBe(3);
  });

  it("counts the links that still let people in, and sharedOut tells Delete what to warn about", async () => {
    const links = [
      { id: "l1", state: "open", role: "view", created_at: 0 },
      { id: "l2", state: "off", role: "view", created_at: 0 },
      { id: "l3", state: "open", role: "view", created_at: 0 },
    ];
    const sharing = { role: "owner", owner: long, people: [{ state: "in" }], links };
    const client = { call: vi.fn(async (name: string) => (name === "sharing" ? sharing : { features: ["share"] })) } as unknown as Client;
    expect((await whoIsIn(client, "t1")).links).toBe(2);
    expect(await sharedOut(client, "t1")).toEqual({ people: 1, links: 2 });
  });

  it("tells no people or links of a server that can't share", async () => {
    const client = { call: vi.fn(async () => ({ features: [] })) } as unknown as Client;
    expect(await sharedOut(client, "t1")).toEqual({ people: 0, links: 0 });
  });

  it("says who else can answer: by name to the owner, and to who can edit as far as the server says who", async () => {
    const mai = { person: { id: "mai", handle: "mai", name: "Mai", server: "s" }, state: "in", role: "edit" };
    const viewer = { ...mai, role: "view" };
    const line = async (role: string, ...people: object[]) =>
      (await whoIsIn({ call: async () => ({ role, owner: long, people }) } as unknown as Client, "t1")).answering;
    expect(await line("owner", mai, viewer, { ...mai, state: "invited" })).toBe("You or Mai can answer. The first answer counts.");
    expect(await line("owner", viewer)).toBe("");
    expect(await line("view", mai)).toBe("");
    expect(await line("edit", mai)).toBe("You or Long can answer. The first answer counts.");
    expect(await line("edit", mai, mai)).toBe("You or 2 others can answer. The first answer counts.");
  });

  it("is told again when somebody comes or goes, and asked of no older server", async () => {
    let change: ((e?: object) => void) | undefined;
    const onChange = ((f: () => void) => {
      change = f;
      return () => (change = undefined);
    }) as unknown as Parameters<typeof watchCount>[0]["onChange"];
    const tell = vi.fn();
    const people = some();
    const { client } = server(["share"], people);
    const stop = watchCount({ client, id: "t1", onChange }, tell);
    await vi.waitFor(() => expect(tell).toHaveBeenLastCalledWith(3, 1));
    people.pop();
    people.push({ state: "in" });
    change?.({ kind: "sharing.changed", thread: "t2" });
    change?.({ kind: "sharing.changed", thread: "t1" });
    await vi.waitFor(() => expect(tell).toHaveBeenLastCalledWith(4, 1));
    expect(tell).toHaveBeenCalledTimes(2);
    stop();
    expect(change).toBeUndefined();

    const older = server([]);
    watchCount({ client: older.client, id: "t1", onChange }, tell);
    await vi.waitFor(() => expect(older.call).toHaveBeenCalledWith("version"));
    await Promise.resolve();
    expect(older.call.mock.calls.map(([name]) => name)).toEqual(["version"]);
  });
});

it("knows the refusal of an app that shows no authors from other conflicts", () => {
  const conflict = (reason?: string) => new ApiError("conflict", "no", 409, undefined, undefined, { reason });
  expect([conflict("needs_update"), conflict("used"), conflict(), undefined].map(needsUpdate)).toEqual([true, false, false, false]);
});

it("never says that you gave an answer that somebody else may have given", () => {
  const reply = (x: object) =>
    ({ id: "r", kind: "answer", post: "p", created_at: 0, ...x }) as unknown as Parameters<typeof answeredLine>[0];
  expect(answeredLine(reply({ verdict: "approve" }))).toBe("Approved");
  expect(answeredLine(reply({ choice: "Retry once", text: "but log it" }))).toBe("Answered Retry once · “but log it”");
  expect(answeredLine(reply({ skipped: true }))).toBe("Skipped this");
});

describe("whose an artifact is", () => {
  const sharing = { role: "view", owner: long, people: [] };
  const on = (version: () => unknown, list: () => unknown = () => sharing) =>
    whose({ call: vi.fn(async (name: string) => (name === "version" ? version() : list())) } as unknown as Client, "t1");
  const fail = (kind: string, status: number) => () => {
    throw new ApiError(kind, "no", status);
  };

  it("is somebody else's or yours, as the server says", async () => {
    const shares = () => ({ features: ["share"] });
    expect(await on(shares)).toEqual({ member: sharing, count: 1, answering: "" });
    expect(await on(shares, () => ({ ...sharing, role: "owner" }))).toEqual({ count: 1, answering: "" });
  });

  it("is yours on a server too old to share an artifact itself", async () => {
    expect(await on(() => ({ features: [] }))).toEqual({});
  });

  it("is not known, rather than yours, while the server can't say", async () => {
    const shares = () => ({ features: ["share"] });
    await expect(on(shares, fail("internal", 500))).rejects.toThrow();
    await expect(on(fail("unavailable", 503))).rejects.toThrow();
  });
});

describe("an invitation", () => {
  it("says who, what kind and what you will see, and never needs a title", () => {
    expect(invitationWords(item())).toEqual({
      title: "Long wants to share a note with you",
      may: "You can edit it and view older versions. Everyone with access will see your name.",
    });
    expect(invitationWords(item({ kind: "upload" })).title).toBe("Long wants to share an upload with you");
    expect(invitationWords(item({ kind: "post", role: "view" }))).toMatchObject({
      title: "Long wants to share an artifact with you",
      may: expect.stringMatching(/^You can view it, older versions too\./),
    });
  });
});

describe("leaving", () => {
  it("tells the server and says so", async () => {
    const call = vi.fn(async () => ({}));
    expect(await leaveOriginal({ call } as unknown as Client, "t1", "Offer")).toBe("You left “Offer”");
    expect(call).toHaveBeenCalledWith("shared-leave", { params: { id: "t1" } });
  });

  it("says that the owner sees it, and that words you wrote stay", () => {
    expect(leaveWords.message({ owner: long, role: "edit" })).toBe(
      "You'll lose access. Long will see that you left. What you wrote stays.",
    );
    expect(leaveWords.message({ owner: long, role: "view" })).toBe("You'll lose access. Long will see that you left.");
  });
});

it("says whom to ask once it closed, and not why", () => {
  expect(closedWords(long)).toEqual({
    title: "No longer available",
    message: "It was deleted, or Long stopped sharing it with you.",
  });
});

it("keeps every separator with the preceding words in sharing details", () => {
  expect(wrapLine("Mai · joined via “Team” · can view")).toBe("Mai\u00a0· joined via “Team”\u00a0· can\u00a0view");
});
