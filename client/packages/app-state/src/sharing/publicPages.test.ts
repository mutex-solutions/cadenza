import { ApiError, type Client } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  endLine,
  hostCan,
  pageLine,
  pagesCount,
  pageState,
  pageStateLine,
  inForceLine,
  pageTitle,
  publicPages,
  renewPage,
  setPage,
  unpublishWords,
} from "./publicPages.ts";

const NOW = Date.UTC(2026, 11, 25, 12);
const DAY = 86_400_000;
const HOUR = DAY / 24;
const page = (x: Partial<SentCopy> = {}): SentCopy => ({
  id: "sc1",
  artifact_id: "t_1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  link: "https://team.test/p/old",
  version: 3,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 0,
  updated_at: 0,
  ...x,
});
const caller = (call: (...a: unknown[]) => Promise<unknown>) => ({ call }) as unknown as Pick<Client, "call">;
const lost = new ApiError("offline", "no answer", 0);

describe("a public page's state", () => {
  it("is active until it is switched off, ends, is taken down or was never confirmed", () => {
    expect(pageState(page(), NOW)).toBe("active");
    expect(pageState(page({ ends_at: NOW + 1 }), NOW)).toBe("active");
    expect(pageState(page({ off: true, ended: true }), NOW)).toBe("off");
    expect(pageState(page({ ended: true }), NOW)).toBe("ended");
    expect(pageState(page({ off: true, state: "taken_down" }), NOW)).toBe("taken_down");
    expect(pageState(page({ state: "unconfirmed" }), NOW)).toBe("unconfirmed");
  });

  it("ends by the clock while the list is open", () => {
    expect(pageState(page({ ends_at: NOW, ended: false }), NOW)).toBe("ended");
  });

  it("lists the open pages apart, newest first, without removed ones and copies to people", () => {
    const { active, shut } = publicPages(
      [
        page({ id: "a", created_at: 1 }),
        page({ id: "off", off: true }),
        page({ id: "b", created_at: 2 }),
        page({ id: "gone", state: "removed" }),
        page({ id: "mai", audience: "person" }),
      ],
      NOW,
    );
    expect(active.map((c) => c.id)).toEqual(["b", "a"]);
    expect(shut.map((c) => c.id)).toEqual(["off"]);
    expect([pagesCount({ active, shut }), pagesCount({ active, shut: [] }), pagesCount({ active: [], shut })]).toEqual([
      "2 active · 1 inactive",
      "2 active",
      "None active · 1 inactive",
    ]);
  });
});

describe("a public page's words", () => {
  afterEach(() => vi.unstubAllEnvs());
  it("was made on the reader's day and expired on the server's (UTC)", () => {
    vi.stubEnv("TZ", "Asia/Ho_Chi_Minh");
    const night = Date.parse("2026-12-09T17:30:00Z");
    expect(pageLine(page({ created_at: night }), NOW)).toBe("version 3 · created 10 Dec");
    expect(endLine(night, NOW)).toBe("Expired 9 Dec");
  });
  it("says when a page ends", () => {
    const at = (left: number) => endLine(NOW + left, NOW);
    expect(endLine(0, NOW)).toBe("Never expires");
    expect(endLine(undefined, NOW)).toBe("Never expires");
    expect([at(7 * DAY), at(5.2 * DAY), at(DAY), at(23 * HOUR), at(1.5 * HOUR), at(1), at(-1)]).toEqual([
      "Expires in 7 days",
      "Expires in 6 days",
      "Expires in 1 day",
      "Expires in 23 hours",
      "Expires in 2 hours",
      "Expires within an hour",
      "Expired 25 Dec",
    ]);
  });

  it("names a page by its name, else by its place, and says one line about it", () => {
    expect(pageTitle(page({ name: "Customer" }), { name: "Acme" })).toBe("Customer");
    expect(pageTitle(page(), { name: "Acme" })).toBe("Page on Acme");
    const created_at = new Date(2026, 11, 16, 12).getTime();
    expect(pageLine(page({ created_at, behind: 1, ends_at: NOW + 6 * DAY, sent_by: "Codex" }), NOW)).toBe(
      "version 3 of 4 · created 16 Dec · expires in 6 days · by Codex",
    );
    expect(pageLine(page({ created_at, ends_at: NOW - 1 }), NOW)).toBe("version 3 · created 16 Dec");
    // A name tells it from the others by itself.
    expect(pageLine(page({ name: "Customer" }), NOW)).toBe("version 3");
  });

  it("says that nobody opens a page that is off or ended", () => {
    expect(pageStateLine(page(), NOW)).toBe("Anyone with the link can view\u00a0it.");
    expect(pageStateLine(page({ off: true, ended: true }), NOW)).toBe("Turn it on and set a later expiry.");
    expect(pageStateLine(page({ off: true, ends_at: NOW - 1 }), NOW)).toBe("Turn it on and set a later expiry.");
    expect(pageStateLine(page({ off: true }), NOW)).toBe("The same link works again when you turn it on.");
    expect(pageStateLine(page({ ended: true }), NOW)).toBe("Set a later date and the same link works again.");
  });

  it("promises no Unpublish for a page whose server is not connected any more, unless it is this one", () => {
    const here = { name: "Home", url: "https://home.test" };
    const gone = { name: "Acme", url: "https://acme.test/p/x", disconnected: true };
    const only = unpublishWords(gone, here);
    expect(only).toMatchObject({ onlyHere: true, action: "Remove from this list", line: "This won't unpublish the page on Acme." });
    expect(only.ask).toBe("Acme is disconnected, so this won't unpublish the page. To unpublish it, open its link signed in to Acme.");
    for (const place of [
      { ...gone, disconnected: false },
      { ...gone, url: "https://home.test/p/x" },
    ])
      expect(unpublishWords(place, here)).toMatchObject({
        action: "Unpublish",
        ask: expect.stringMatching(/^The link stops working for good\./),
      });
  });
});

describe("changing a public page", () => {
  it("reads back what the page's server has when the answer was lost", async () => {
    const call = vi
      .fn()
      .mockRejectedValueOnce(lost)
      .mockResolvedValueOnce(page({ off: true }));
    await expect(setPage(caller(call), "sc1", { on: false })).rejects.toBe(lost);
    expect(call.mock.calls.map((c) => c[1])).toEqual([
      { params: { id: "sc1" }, body: { on: false } },
      { params: { id: "sc1" }, body: {} },
    ]);
  });

  it("doesn't read back after a refusal", async () => {
    const no = new ApiError("invalid", "too far", 400);
    const call = vi.fn().mockRejectedValue(no);
    await expect(setPage(caller(call), "sc1", { ends_at: 1 })).rejects.toBe(no);
    expect(call).toHaveBeenCalledOnce();
  });

  it("repeats the reset with the old link so a lost answer creates only one new link", async () => {
    const call = vi
      .fn()
      .mockRejectedValueOnce(lost)
      .mockResolvedValueOnce(page({ link: "https://team.test/p/new" }));
    expect((await renewPage(caller(call), page())).link).toBe("https://team.test/p/new");
    expect(call.mock.calls.map((c) => c[1].body)).toEqual([{ link: "https://team.test/p/old" }, { link: "https://team.test/p/old" }]);
  });

  it("asks the page's server what it can do, but not this one before it is set up", async () => {
    const call = vi.fn().mockResolvedValue({ set_pages: false, tell: false, match_email: false });
    expect(await hostCan(caller(call), "")).toEqual({ setPages: true, tell: true, matchEmail: true });
    expect(call).not.toHaveBeenCalled();
    expect(await hostCan(caller(call), "h1" satisfies ShareHost["id"])).toEqual({ setPages: false, tell: false, matchEmail: false });
  });
});

it("says the name of the page in force, or who reads it when it has none, and your version when it is behind", () => {
  expect(inForceLine(page())).toBe("Anyone with the link can view\u00a0it.");
  expect(inForceLine(page({ version: 3, behind: 1 }))).toBe("Anyone with the link can view\u00a0it. You are at version\u00a04.");
  expect(inForceLine(page({ name: "Customer" }))).toBe("“Customer”");
  expect(inForceLine(page({ name: "Customer", version: 3, behind: 1 }))).toBe("“Customer” · You are at version\u00a04.");
});
