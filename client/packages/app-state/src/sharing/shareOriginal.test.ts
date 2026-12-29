import { ApiError, type Client } from "@cadenza/app-transport";
import type { ArtifactSharing, FirstShare, SentCopy, ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { afterEach, describe, expect, it, vi } from "vitest";
import { NameLine } from "../names/nameLine.ts";
import { PeopleList } from "../people/peopleList.ts";
import { firstShareWords, neverShared } from "./firstShare.ts";
import { readRecipient } from "./recipient.ts";
import {
  beginLinkCopy,
  cameBy,
  LinkMaker,
  linkHolds,
  renewShareLink,
  SHARE_START,
  shareChoicesLine,
  shareLinkLine,
  shareLinks,
  shareLinkState,
  shareLinkStateLine,
  staysLine,
} from "./shareLinks.ts";
import {
  giveOriginal,
  linkToRenew,
  onePersonRoom,
  outCount,
  personKey,
  removePersonWords,
  sharedName,
  sharedPersonLine,
  watchSharing,
} from "./sharePeople.ts";

const DAY = 86_400_000;
const NOW = new Date(2026, 11, 25, 21, 55).getTime();
const lost = new ApiError("offline", "no answer", 0);

const link = (over: Partial<ShareLink> = {}): ShareLink => ({
  id: "sl1",
  artifact_id: "t1",
  name: "Customer",
  role: "view",
  state: "open",
  ends_at: NOW + 6 * DAY,
  created_at: NOW - DAY,
  ...over,
});
const person = (name: string, over: Partial<SharedWith> = {}): SharedWith => ({
  person: { id: `p_${name}`, handle: name.toLowerCase(), name, server: "" },
  role: "view",
  state: "in",
  came_by: "handle",
  at: new Date(2026, 11, 25, 18, 5).getTime(),
  ...over,
});
const hoa = person("Hoa", { came_by: "link", link_id: "sl1" });
const asClient = (call: unknown) => ({ call }) as unknown as Pick<Client, "call">;

describe("before the first share", () => {
  const first: FirstShare = { versions: 3, files: 0, comments: 2, pages: 0, check: { state: "clean" } };

  it("says in one sentence what they will see, and never that they see a note while it is typed", () => {
    expect(firstShareWords(first)).toEqual({
      all: "People you share with see everything: all 3 versions and 2 comments, your answers to agents, and later changes.",
      check: "No passwords or keys found.",
      warn: false,
    });
    expect(firstShareWords({ ...first, versions: 1, files: 1, comments: 0 }).all).toBe(
      "People you share with see everything: 1 file, your answers to agents, and later changes.",
    );
    expect(firstShareWords({ ...first, comments: 0, pages: 9 }).all).toBe(
      "People you share with see everything: all 3 versions and 9 pages, collapsed sections, your answers to agents, and later changes.",
    );
    expect(firstShareWords({ ...first, versions: 1, comments: 0 }).all).toBe(
      "People you share with see everything: every version, your answers to agents, and later changes.",
    );
    expect(firstShareWords(undefined).all).toBe(
      "People you share with see everything: every version, file and comment, your answers to agents, and later changes.",
    );
    for (const f of [first, undefined]) expect(firstShareWords(f).all).not.toMatch(/as you (write|type)|for them too/);
  });

  it("names the version that seems to contain a password, and never calls an unfinished or unknown look clean", () => {
    const check = (c: FirstShare["check"]) => firstShareWords({ ...first, check: c });
    expect(check({ state: "found", number: 2, version: 4, kind: "api-key", where: "text" }).check).toMatch(
      /^Version 2 seems to contain an API key, and there may be more\. They'll see it\. Change it wherever it's used/,
    );
    // A draft is not shared until it is a version: nobody sees it yet.
    expect(check({ state: "found", kind: "new-one", where: "draft" }).check).toBe(
      "Your draft seems to contain a password or key, and there may be more. Remove it before you share, and change it wherever it's used.",
    );
    expect(check({ state: "found", version: 4, where: "file" }).check).toMatch(/^A file in an older version seems/);
    for (const state of ["unfinished", "something-new"]) {
      expect(check({ state })).toMatchObject({ check: "Couldn't check every version for passwords and keys.", warn: true });
    }
    expect(firstShareWords("failed").warn).toBe(true);
    expect(firstShareWords(undefined).check).toBe("Checking for passwords and keys…");
  });

  it("offers a copy only when the latest version would be without the password", () => {
    const said = (c: Partial<FirstShare["check"]>) => firstShareWords({ ...first, check: { state: "found", ...c } }).check;
    expect(said({ number: 2, version: 4, where: "text" })).toMatch(/, or send a copy of the latest version instead\.$/);
    expect(said({ number: 3, version: 5, where: "text" })).not.toMatch(/copy/);
    expect(said({ version: 4, where: "file" })).not.toMatch(/copy/);
    expect(said({ where: "draft" })).not.toMatch(/copy/);
  });

  it("names the title, a comment or a question with its answer, and what helps there", () => {
    const said = (c: Partial<FirstShare["check"]>, versions = 3) =>
      firstShareWords({ ...first, versions, check: { state: "found", ...c } }).check;
    expect(said({ where: "title", kind: "api-key" })).toBe(
      "The title seems to contain an API key, and there may be more. Remove it before you share, and change it wherever it's used.",
    );
    expect(said({ where: "reply" })).toBe(
      "A comment seems to contain a password or key, and there may be more. They'll see it. Change it wherever it's used, or send a copy of the latest version instead.",
    );
    expect(said({ where: "question", kind: "private-key" }, 1)).toBe(
      "A question or its answer seems to contain a private key, and there may be more. They'll see it. Change it wherever it's used, or send a copy of the latest version instead.",
    );
    // No version to copy, or none that was looked at yet.
    for (const line of [said({ where: "question" }, 0), said({ where: "question", version: 4 })])
      expect(line).toBe(
        "A question or its answer seems to contain a password or key, and there may be more. They'll see it. Change it wherever it's used.",
      );
    // A place a later server names reads as before.
    for (const where of ["later", "toString"])
      expect(said({ where })).toBe(
        "An older version seems to contain a password or key, and there may be more. They'll see it. Change it wherever it's used.",
      );
  });

  it("is the first until somebody is in, invited, or could come by a link", () => {
    expect(neverShared({ people: [], links: [] })).toBe(true);
    expect(neverShared({ people: [hoa], links: [] })).toBe(false);
    expect(neverShared({ people: [], links: [link({ ends_at: 0 })] })).toBe(false);
  });
});

describe("links", () => {
  afterEach(() => vi.unstubAllEnvs());
  it("was made on the reader's day and expires on the server's (UTC)", () => {
    vi.stubEnv("TZ", "Asia/Ho_Chi_Minh");
    const night = Date.parse("2026-12-29T17:30:00Z");
    const one = link({ name: "", created_at: night - 20 * DAY, ends_at: night });
    expect(shareLinkLine(one, [], NOW)).toContain("created 10\u00a0Dec");
    expect(shareLinkStateLine(one, NOW)).toBe("Anyone with the link can join. Expires 29\u00a0Dec.");
  });
  it("says the choices in force", () => {
    expect(shareChoicesLine(SHARE_START, NOW)).toEqual({
      line: "Can view",
      more: "expires in 7\u00a0days · anyone\u00a0with\u00a0the\u00a0link",
    });
    expect(shareChoicesLine({ role: "edit", days: 0, onePerson: true, name: "Binh" }, NOW)).toEqual({
      line: "Can edit",
      more: "“Binh” · never\u00a0expires · one\u00a0person",
    });
    expect(linkHolds(link(), NOW)).toEqual({ line: "Can view", more: "anyone\u00a0with\u00a0the\u00a0link" });
    // Nobody else can come by a used link, whatever its end was.
    expect(linkHolds(link({ state: "used", one_person: true }), NOW).more).toBe("one\u00a0person");
  });

  it("counts a link as ended by the clock, and never an unknown state as active", () => {
    expect(shareLinkState(link({ ends_at: NOW }), NOW)).toBe("ended");
    expect(shareLinkState(link({ state: "used", ends_at: NOW - 1 }), NOW)).toBe("used");
    // No later end lets somebody in again: only a reset does.
    expect(shareLinkState(link({ state: "ended", used_by: hoa.person, ends_at: NOW - 1 }), NOW)).toBe("used");
    expect(shareLinkState(link({ state: "later-word" }), NOW)).toBe("off");
    const all = [link({ id: "a", state: "off" }), link({ id: "b", created_at: 1 }), link({ id: "c" })];
    const { active, shut } = shareLinks(all, NOW);
    expect([active.map((l) => l.id), shut.map((l) => l.id)]).toEqual([["c", "b"], ["a"]]);
  });

  it("shows the limit before copying a one-person link and separates it from expiry", () => {
    const one = link({ one_person: true });
    expect.soft(shareLinkLine(one, [], NOW)).toContain("one\u00a0person");
    expect(shareLinkStateLine(one, NOW)).toBe("Only the first person to accept can join. Expires 31\u00a0Dec.");
  });

  it("says who joined via it", () => {
    const people = [hoa, person("Mai"), person("Thu", { state: "invited", came_by: "link", link_id: "sl1" })];
    expect(cameBy(link(), people)).toEqual([hoa]);
    expect(shareLinkLine(link(), people, NOW)).toBe("can\u00a0view · Hoa joined · expires in 6\u00a0days");
    expect(shareLinkLine(link({ state: "off", role: "edit" }), [], NOW)).toBe("can\u00a0edit");
    expect(shareLinkLine(link({ name: "" }), [], NOW)).toMatch(/ · created \d+\u00a0Dec$/);
  });

  it("says in the popups that one person won't be removed, that no one will with several, and nothing with none", () => {
    expect(staysLine([hoa])).toBe("Hoa won't\u00a0be\u00a0removed.");
    expect(staysLine([hoa, hoa])).toBe("No one will be removed.");
    expect(staysLine([])).toBe("");
  });

  it("calls a link a link in every state, and says what a reset does not do", () => {
    const one = { one_person: true, ends_at: undefined };
    expect(shareLinkStateLine(link(one), NOW)).toBe("Only the first person to accept can join.");
    expect(shareLinkStateLine(link({ state: "off", ends_at: NOW - 1 }), NOW)).toBe("Turn it on and set a later expiry.");
    const usedOff = link({ state: "off", one_person: true, used_by: hoa.person });
    expect(shareLinkStateLine(usedOff, NOW)).toBe("Turn it on and reset the link to let one more person join.");
    expect(shareLinkStateLine({ ...usedOff, ends_at: NOW - 1 }, NOW)).toBe("Turn it on, reset the link and set a later expiry.");
    expect(shareLinkStateLine(link({ state: "off" }), NOW)).toBe("The same link works again when you turn it on.");
    expect(shareLinkStateLine(link({ state: "used", ...one }), NOW)).toBe("Reset the link to let one more person join.");
    // A reset keeps the end: a used link that has also expired needs a later date too.
    expect(shareLinkStateLine(link({ state: "ended", used_by: hoa.person, one_person: true, ends_at: NOW - 1 }), NOW)).toBe(
      "Reset the link and set a later date to let one more person join.",
    );
    expect(shareLinkStateLine(link({ ends_at: NOW - 1 }), NOW)).toBe("Set a later date and the same link works again.");
    for (const l of [
      link(),
      link({ state: "off" }),
      link({ state: "used", ...one }),
      link({ ends_at: NOW - 1 }),
      link({ state: "taken_down" }),
    ]) {
      expect(shareLinkStateLine(l, NOW)).not.toMatch(/address|come/i);
    }
  });
});

describe("LinkMaker", () => {
  const made = () => link({ ends_at: 0, address: "https://x.test/l/abc" });
  const maker = (call: ReturnType<typeof vi.fn>) => ({
    m: new LinkMaker(asClient(call)),
    ids: () => call.mock.calls.filter((c) => c[0] === "share-link-create").map((c) => c[1].body.send_id as string),
  });

  it("asks for the same link again only after a lost answer to the same choices", async () => {
    const call = vi.fn().mockRejectedValueOnce(lost).mockResolvedValue(made());
    const { m, ids } = maker(call);
    await expect(m.make("t1", SHARE_START)).rejects.toBe(lost);
    await m.make("t1", SHARE_START);
    await m.make("t1", SHARE_START);
    expect(ids()[0]).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
    expect(ids()[1]).toBe(ids()[0]);
    expect(ids()[2]).not.toBe(ids()[0]);
    call.mockRejectedValue(lost);
    await m.make("t1", SHARE_START).catch(() => undefined);
    await m.make("t1", { ...SHARE_START, role: "edit" }).catch(() => undefined);
    expect(ids()[4]).not.toBe(ids()[3]);
  });

  it("starts anew once the server says that the link was deleted", async () => {
    const { m, ids } = maker(vi.fn().mockRejectedValue(new ApiError("conflict", "this link was deleted", 409)));
    await m.make("t1", SHARE_START).catch(() => undefined);
    await m.make("t1", SHARE_START).catch(() => undefined);
    expect(ids()[1]).not.toBe(ids()[0]);
  });

  it("copies the newest open link with the same choices", async () => {
    const call = vi.fn(async (_name: string, _o: unknown) => made());
    const m = new LinkMaker(asClient(call));
    const now = Date.now();
    const week = { created_at: now - DAY, ends_at: now + 6 * DAY, name: undefined };
    const there = [link({ ...week, id: "old", created_at: now - 2 * DAY, ends_at: now + 5 * DAY }), link({ ...week, id: "new" })];
    const got = await m.copy("t1", SHARE_START, there);
    expect(got.made).toBe(false);
    expect(call).toHaveBeenCalledWith("share-link-address", { params: { id: "new" } });
  });

  it("makes another link when the choices differ, the link is shut, or it is for one person nobody named", async () => {
    const now = Date.now();
    const week = { created_at: now, ends_at: now + 7 * DAY, name: undefined };
    const one = { ...SHARE_START, onePerson: true };
    const cases = [
      [SHARE_START, link({ ...week, role: "edit" })],
      [SHARE_START, link({ ...week, state: "off" })],
      [SHARE_START, link({ ...week, ends_at: now + DAY })],
      [SHARE_START, link({ ...week, ends_at: undefined })],
      [SHARE_START, link({ ...week, created_at: now - 4 * DAY, ends_at: now + 3 * DAY })],
      [SHARE_START, link({ ...week, name: "Customer" })],
      [one, link({ ...week, one_person: true })],
    ] as const;
    for (const [choices, there] of cases) {
      const call = vi.fn(async () => made());
      expect((await new LinkMaker(asClient(call)).copy("t1", choices, [there])).made).toBe(true);
    }
    const named = vi.fn(async () => link({ ...week, address: "https://x.test/l/abc" }));
    const kept = await new LinkMaker(asClient(named)).copy("t1", { ...one, name: "Binh" }, [
      link({ ...week, one_person: true, name: "Binh" }),
    ]);
    expect(kept.made).toBe(false);
  });

  it("sends 0 for a link that never ends, which the server takes for never and not for its usual week", async () => {
    const call = vi.fn(async (_name: string, _o: { body: Record<string, unknown> }) => made());
    await new LinkMaker(asClient(call)).make("t1", { ...SHARE_START, days: 0 }, "long");
    expect(call.mock.calls[0]?.[1].body).toMatchObject({ role: "view", ends_at: 0, as: "long" });
  });
});

describe("renewShareLink", () => {
  it("names the old link, and asks once more after a lost answer", async () => {
    const call = vi
      .fn()
      .mockResolvedValueOnce(link({ address: "https://x.test/l/old" }))
      .mockRejectedValueOnce(lost)
      .mockResolvedValue(link({ address: "https://x.test/l/new" }));
    expect((await renewShareLink(asClient(call), "sl1")).address).toBe("https://x.test/l/new");
    const asked = call.mock.calls.filter((c) => c[0] === "share-link-renew").map((c) => c[1].body.address);
    expect(asked).toEqual(["https://x.test/l/old", "https://x.test/l/old"]);
  });

  it("still resets a link when the server can't read the old one", async () => {
    const call = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("conflict", "can't show it", 409))
      .mockResolvedValue(link());
    await renewShareLink(asClient(call), "sl1");
    expect(call).toHaveBeenLastCalledWith("share-link-renew", { params: { id: "sl1" }, body: { address: "" } });
  });
});

describe("people", () => {
  it("says how each came, and names an address that has not accepted by the address alone", () => {
    expect(sharedPersonLine(hoa, [link()], NOW)).toBe("@hoa · joined via “Customer” · today\u00a018:05");
    expect(sharedPersonLine(hoa, [], NOW)).toBe("@hoa · joined via a deleted link · today\u00a018:05");
    expect(sharedPersonLine(person("Mai", { at: new Date(2026, 11, 24, 9).getTime() }), [], NOW)).toBe(
      "@mai · invited by you · yesterday\u00a009:00",
    );
    expect(sharedPersonLine(person("Mai", { came_by: undefined, at: undefined }), [], NOW)).toBe("@mai");
    expect(sharedPersonLine(person("Mai", { closed: true }), [], NOW)).toMatch(/ · account suspended$/);
    const thu: SharedWith = { to: "thu@example.com", role: "view", state: "invited", link_id: "sl9", at: NOW };
    expect(sharedName(thu)).toBe("thu@example.com");
    expect(sharedPersonLine(thu, [], NOW)).toBe("Invited today\u00a021:55");
    // The mailed link was taken down after a report.
    expect(sharedPersonLine({ ...thu, taken_down: true }, [], NOW)).toBe("Invited today\u00a021:55 · taken down");
    // Where the page says how they came, the line doesn't.
    expect(sharedPersonLine(hoa, undefined, NOW)).toBe("@hoa · today\u00a018:05");
    expect([personKey(hoa), personKey(thu)]).toEqual(["p_Hoa", "sl9"]);
  });

  it("counts who is in, invited and what is open", () => {
    const sharing = { people: [hoa, person("Mai", { state: "invited" })], links: [link(), link({ state: "off" })] };
    expect(outCount(sharing, [], NOW)).toBe("Shared with 1 · 1 invited · 1\u00a0link");
    expect(outCount({ people: [], links: [link({ state: "off" })] }, [], NOW)).toBe("no active links");
    expect(outCount({ people: [], links: [] }, [], NOW)).toBe("");
  });

  it("counts pages and copies where nobody has the artifact itself", () => {
    const page = { audience: "public", state: "public" } as SentCopy;
    const copy = { audience: "person", state: "sent", to: "@bao" } as SentCopy;
    const none = { people: [], links: [] };
    expect(outCount(none, [])).toBe("");
    expect(outCount(none, [{ ...copy, audience: "link" }, copy])).toBe("1 copy sent · 1 copy link");
    expect(outCount(none, [page])).toBe("1 public page");
    expect(outCount(none, [page, page, copy, copy])).toBe("2 public pages · 2 copies sent");
    expect(outCount({ people: [hoa], links: [] }, [page])).toBe("Shared with 1");
  });

  it("offers to reset only the link they used, while it is there", () => {
    const binh = link({ id: "sl1", name: "Binh", one_person: true, state: "used" });
    expect(linkToRenew(hoa, [binh])).toBe(binh);
    expect(linkToRenew(hoa, [])).toBeUndefined();
    expect(linkToRenew(hoa, [{ ...binh, state: "taken_down" }])).toBeUndefined();
    expect(linkToRenew(person("Mai", { link_id: "sl1" }), [binh])).toBeUndefined();
    expect(removePersonWords(hoa, link()).renew?.line).toBe("The old link stops working.");
    expect(removePersonWords(hoa, binh)).toMatchObject({
      title: "Remove Hoa?",
      line: "They'll lose access and can't rejoin by link.",
      note: "They may have kept what they saw.",
      // A reset keeps nobody out who holds the new link: the old one stops.
      renew: { title: "Also reset “Binh”", line: "The old link stops working. The new one is for one person." },
    });
    expect(removePersonWords(person("Mai", { state: "invited" }))).toMatchObject({
      title: "Revoke invitation?",
      line: "Mai won't be able to accept it.",
      row: "Revoke invitation",
      action: "Revoke",
      done: "Invitation revoked",
      note: "",
    });
  });
});

describe("giveOriginal", () => {
  async function give(days: 0 | 1 | 7 | 30, call = vi.fn()) {
    call.mockImplementation(async (name: string) =>
      name === "people" ? { handle: "long", people_field: "known" } : { with: {}, no_mail: true },
    );
    const client = asClient(call);
    const people = new PeopleList(readRecipient);
    people.type("@mai, thu@example.com,");
    const line = new NameLine(client);
    await line.load();
    const done = await giveOriginal(client, people, { id: "t1", choices: { role: "edit", days }, line });
    return { done, bodies: call.mock.calls.filter((c) => c[0] === "share-give").map((c) => c[1].body) };
  }

  it("asks once for each person, with the role", async () => {
    const { done, bodies } = await give(7);
    expect(done).toMatchObject({ sent: ["@mai", "thu@example.com"], failed: [], noMail: true });
    expect(bodies).toEqual(
      ["@mai", "thu@example.com"].map((to) => ({ to, role: "edit", ends_at: expect.any(Number), ends_in_days: 7, as: "long" })),
    );
  });

  it("keeps an invitation within the 30 days the server takes, also with a clock a little ahead", async () => {
    for (const days of [0, 30] as const) {
      const { bodies } = await give(days);
      expect(bodies[0].ends_at).toBeLessThan(Date.now() + 30 * DAY - 60_000);
      expect(bodies[0].ends_at).toBeGreaterThan(Date.now() + 29 * DAY);
      expect(bodies[0].ends_in_days).toBe(30);
    }
  });

  it("has room for one person, whoever it was, and for the same one again after a lost answer", () => {
    const people = new PeopleList(readRecipient);
    const room = (given?: Parameters<typeof onePersonRoom>[1]) => {
      const { line, send, copy } = onePersonRoom(people, given);
      return [send, copy, line.split(".")[0]];
    };
    expect(room()).toEqual([true, true, ""]);
    people.type("@Mai,");
    expect(room({ to: "@mai" })).toEqual([false, false, "Invited @mai"]);
    expect(room({ to: "@mai", lost: true })).toEqual([true, false, ""]);
    expect(room({ to: "" })).toEqual([false, true, "This link is for one person"]);
    people.type("@bao,");
    expect(room({ to: "@mai", lost: true })).toEqual([false, false, "@mai may already have it, and it's for one person"]);
    expect(room()).toEqual([false, true, "This is for one person"]);
  });
});

describe("watchSharing", () => {
  const start = { role: "owner", owner: hoa.person, people: [], copies: [], links: [link()] } as unknown as ArtifactSharing;

  /** Reads are answered by hand, so one can be overtaken. */
  async function watching() {
    const answers: ((s: ArtifactSharing) => void)[] = [];
    const client = asClient(() => new Promise((done) => answers.push(done)));
    let tell: (e: { seq: number; at: number; kind: string; thread: string }) => void = () => undefined;
    const onChange = (fn: typeof tell) => {
      tell = fn;
      return () => undefined;
    };
    const seen: ArtifactSharing[] = [];
    const watch = watchSharing(
      { client, id: "t1", onChange: onChange as never },
      { loaded: (s) => void seen.push(s), failed: () => undefined },
    );
    const answer = async (n: number, s: ArtifactSharing) => {
      answers[n]?.(s);
      await new Promise((done) => setTimeout(done));
    };
    await answer(0, start);
    return { answers, answer, seen, watch, changed: (thread = "t1") => tell({ seq: 1, at: 1, kind: "sharing.changed", thread }) };
  }

  it("reads again for this artifact's changes, and keeps a changed link over a read begun before", async () => {
    const { answers, answer, seen, watch, changed } = await watching();
    expect(seen).toHaveLength(1);
    changed("other");
    expect(answers).toHaveLength(1);
    changed();
    expect(answers).toHaveLength(2);
    watch.put(link({ state: "off", address: "https://x.test/l/secret" }));
    await answer(1, start);
    expect(seen.at(-1)?.links).toEqual([link({ state: "off" })]);
    watch.put(link({ id: "sl2" }));
    expect(seen.at(-1)?.links.map((l) => l.id)).toEqual(["sl2", "sl1"]);
  });

  it("asks again for what a read overtaken by a changed link had to say", async () => {
    const { answers, answer, seen, watch, changed } = await watching();
    changed();
    watch.put(link({ state: "off" }));
    await answer(1, { ...start, people: [hoa] });
    expect(answers).toHaveLength(3);
    await answer(2, { ...start, people: [hoa], links: [link({ state: "off" })] });
    expect(seen.at(-1)).toMatchObject({ people: [hoa], links: [{ state: "off" }] });
    watch.put(link({ state: "open" }));
    expect(answers).toHaveLength(3);
  });

  it("takes out a deleted link and somebody removed, and shows a new role, before it is read again", async () => {
    const { answer, seen, watch, changed } = await watching();
    changed();
    await answer(1, { ...start, people: [hoa, person("Mai")] });
    watch.putPerson(personKey(hoa), { ...hoa, role: "edit" });
    expect(seen.at(-1)?.people.map((p) => p.role)).toEqual(["edit", "view"]);
    watch.dropPerson(personKey(hoa));
    watch.dropLink("sl1");
    expect(seen.at(-1)).toMatchObject({ people: [{ person: { name: "Mai" } }], links: [] });
  });
});

it("checks the first share when no link still lets anyone in", () => {
  expect(neverShared({ people: [], links: [link({ state: "off" })] })).toBe(true);
});

it("does not offer a link switched off since the list was read", async () => {
  const was = link({ name: undefined, ends_at: 0 });
  const off = { ...was, state: "off", address: "https://x.test/l/abc" };
  const m = new LinkMaker(asClient(vi.fn(async () => off)));
  await expect(m.copy("t1", { ...SHARE_START, days: 0 }, [was])).rejects.toThrow();
});

it("does not copy a link closed before a lost creation reply is retried", async () => {
  const off = link({ state: "off", address: "https://x.test/l/abc" });
  const m = new LinkMaker(asClient(vi.fn().mockRejectedValueOnce(lost).mockResolvedValue(off)));
  await expect(m.make("t1", SHARE_START)).rejects.toBe(lost);
  await expect(m.make("t1", SHARE_START)).rejects.toThrow(/no longer active/);
});

it("only the latest link press can copy, until its view closes", () => {
  const first = beginLinkCopy();
  const next = beginLinkCopy();
  expect(first.current()).toBe(false);
  first.cancel();
  expect(next.current()).toBe(true);
  next.cancel();
  expect(next.current()).toBe(false);
  expect(first.current()).toBe(false);
});

it("excludes suspended people without counting them as invited", () => {
  expect(outCount({ people: [person("Hoa"), person("Mai", { closed: true })], links: [] }, [])).toBe("Shared with 1");
});
