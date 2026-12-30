import { describe, expect, it } from "vitest";
import { libItem } from "../test/library.ts";
import { RECENT_LIMIT, forgetRecent, parseRecent, rememberOpened, serializeRecent, type RecentEntry } from "./recent.ts";
import { artifactOpened, artifactUrl } from "./opened.ts";
import { linkOpened } from "./recent.ts";
import { recentLabel, recentLine, recentMatching, recentSource, recentTitle, recentWhen } from "./listWords.ts";
import { recentItem, rowNewLabel } from "./wording.ts";
import { RecentStore } from "./store.ts";

const HOUR = 3600_000;
const art = (id: string, openedAt: number, extra: Partial<RecentEntry> = {}): RecentEntry => ({
  url: `https://c.example.com/a/${id}`,
  kind: "artifact",
  title: `Artifact ${id}`,
  where: "Home",
  source: "",
  id,
  openedAt,
  ...extra,
});
const pub: RecentEntry = {
  url: "https://cadenza.mutex.solutions/p/abc",
  kind: "public",
  title: "",
  where: "cadenza.mutex.solutions",
  openedAt: 5,
};

describe("rememberOpened", () => {
  it("puts the newest first, once per address, and keeps a known title", () => {
    let list = rememberOpened([], art("a", 1));
    list = rememberOpened(list, { ...pub, title: "Release notes" });
    list = rememberOpened(list, art("a", 9));
    list = rememberOpened(list, { ...pub, openedAt: 10 });
    expect(list.map((e) => [e.url, e.openedAt, e.title])).toEqual([
      [pub.url, 10, "Release notes"],
      ["https://c.example.com/a/a", 9, "Artifact a"],
    ]);
  });
  it("keeps only the newest entries", () => {
    let list: RecentEntry[] = [];
    for (let i = 0; i < RECENT_LIMIT + 5; i++) list = rememberOpened(list, art(String(i), i));
    expect(list).toHaveLength(RECENT_LIMIT);
    expect(list[0]?.id).toBe(String(RECENT_LIMIT + 4));
  });
  it("forgets one", () => {
    expect(forgetRecent([art("a", 1), pub], pub.url)).toEqual([art("a", 1)]);
  });
});

describe("parseRecent", () => {
  it("reads what it wrote, newest first", () => {
    const list = [art("a", 1), { ...pub, openedAt: 7 }];
    expect(parseRecent(serializeRecent(list))).toEqual([{ ...pub, openedAt: 7 }, art("a", 1)]);
  });
  it("drops what it can't read and never throws", () => {
    expect(parseRecent(null)).toEqual([]);
    expect(parseRecent("{")).toEqual([]);
    expect(parseRecent('{"a":1}')).toEqual([]);
    expect(parseRecent(JSON.stringify([null, { url: "u", kind: "bogus", openedAt: 1 }, { url: "u", kind: "public" }, pub, pub]))).toEqual([
      pub,
    ]);
  });
});

describe("links and addresses", () => {
  it("turns a public or shared link into an entry, in its canonical form", () => {
    expect(linkOpened("cadenza://open?url=https%3A%2F%2FC.example.com%2Fs%2Fxyz", "Plan")).toEqual({
      url: "https://c.example.com/s/xyz",
      kind: "shared",
      title: "Plan",
      where: "c.example.com",
    });
    expect(linkOpened("https://c.example.com/a/t_1")).toBeNull();
    expect(linkOpened("hello")).toBeNull();
  });
  it("names an artifact by its source's address, with its kind line when known", () => {
    expect(artifactUrl("https://c.example.com/", "t 1")).toBe("https://c.example.com/a/t%201");
    const a = { source: "home", origin: "https://c.example.com", where: "Home", id: "t1", title: "Plan" };
    expect(artifactOpened(a)).toEqual({
      url: "https://c.example.com/a/t1",
      kind: "artifact",
      title: "Plan",
      where: "Home",
      source: "home",
      id: "t1",
    });
    expect(artifactOpened({ ...a, what: "Plan · version 2" }).what).toBe("Plan · version 2");
  });
});

describe("wording", () => {
  const now = 10 * HOUR;
  it("says what each entry is and where", () => {
    expect(recentLine(art("a", 0, { what: "Plan · version 2" }))).toBe("Plan · version 2 · Home");
    expect(recentLine(art("a", 0))).toBe("Artifact · Home");
    expect(recentLine(pub)).toBe("Public page · cadenza.mutex.solutions");
    expect(recentTitle(pub)).toBe("Public page on cadenza.mutex.solutions");
    expect(recentTitle({ ...pub, kind: "shared", title: "Plan" })).toBe("Plan");
  });
  it("says when it was opened", () => {
    expect(recentWhen(art("a", now - 10_000), now)).toBe("opened just now");
    expect(recentWhen(art("a", now - 3 * HOUR), now)).toBe("opened 3h ago");
    expect(recentWhen(art("a", Date.UTC(2026, 0, 2)), Date.UTC(2026, 2, 1))).toMatch(/^opened Jan \d$/);
  });
  it("reads as one line for screen readers", () => {
    expect(recentLabel(art("a", now - 3 * HOUR), now, "updated since you opened it")).toBe(
      "Artifact a, Artifact · Home, opened 3h ago, updated since you opened it",
    );
  });
  it("finds entries by title or place", () => {
    const list = [art("a", 2, { title: "Checkout" }), pub];
    expect(recentMatching(list, " check ").map((e) => e.url)).toEqual([list[0]?.url]);
    expect(recentMatching(list, "MUTEX")).toEqual([pub]);
    expect(recentMatching(list, "")).toEqual(list);
  });
});

describe("new marks", () => {
  const shared = libItem("sh", { author: "shared", shared_url: "https://c.example.com/s/xyz", updated_at: 100 });
  const opened = (at: number): RecentEntry => ({ url: "https://c.example.com/s/xyz", kind: "shared", title: "", where: "c", openedAt: at });
  it("only announces a change since opening when the same artifact was opened before the update", () => {
    const mine = libItem("a", { unread: true, updated_at: 100 });
    expect(rowNewLabel(mine, [], "")).toBe("new");
    expect(rowNewLabel(mine, [art("a", 50, { source: "elsewhere" })], "")).toBe("new");
    expect(rowNewLabel(mine, [art("a", 100)], "")).toBe("new");
    expect(rowNewLabel(mine, [art("a", 50)], "")).toBe("updated since you opened it");
    expect(rowNewLabel({ ...mine, unread: false }, [art("a", 50)], "")).toBe("");
    expect(rowNewLabel({ ...mine, status: "archived" }, [art("a", 50)], "")).toBe("");
  });
  it("uses the copy's canonical shared link as its opening history", () => {
    expect(rowNewLabel(shared, [], "")).toBe("new");
    expect(rowNewLabel({ ...shared, shared_url: "https://C.example.com/s/xyz/?ref=library" }, [opened(50)], "")).toBe(
      "updated since you opened it",
    );
    expect(rowNewLabel(shared, [opened(150)], "")).toBe("");
  });
  it("finds an entry's row in the library", () => {
    const mine = libItem("a");
    expect(recentItem(art("a", 0), [shared, mine])).toBe(mine);
    expect(recentItem(opened(1), [mine, shared])).toBe(shared);
    expect(recentItem(pub, [mine, shared])).toBeUndefined();
  });
});

describe("RecentStore", () => {
  const shelf = (raw: string | null) => {
    const s = { raw, writes: 0, read: () => Promise.resolve(s.raw), write: (r: string) => void ((s.raw = r), s.writes++) };
    return s;
  };
  const flush = () => new Promise((r) => setTimeout(r, 0));

  it("loads the saved list and saves each change", async () => {
    const sh = shelf(serializeRecent([art("a", 1)]));
    let now = 50;
    const s = new RecentStore({ shelf: sh, now: () => now });
    let changes = 0;
    s.subscribe(() => changes++);
    await s.load();
    s.opened({ ...pub });
    now = 60;
    s.opened({ url: art("b", 0).url, kind: "artifact", title: "B", where: "Home", source: "", id: "b" });
    await flush();
    expect(parseRecent(sh.raw).map((e) => [e.url, e.openedAt])).toEqual([
      [art("b", 0).url, 60],
      [pub.url, 50],
      [art("a", 1).url, 1],
    ]);
    s.remove(pub.url);
    expect(s.getState().entries).toHaveLength(2);
    const kept = s.getState().entries;
    s.clear();
    await flush();
    expect(sh.raw).toBe("[]");
    s.restore(kept);
    expect(s.getState().entries).toBe(kept);
    expect(changes).toBe(6);
  });
  it("keeps what was opened before the saved list arrived, without losing the saved list", async () => {
    const sh = shelf(serializeRecent([art("a", 1)]));
    const s = new RecentStore({ shelf: sh, now: () => 9 });
    s.opened({ ...pub });
    await flush();
    expect(sh.writes).toBe(0);
    await s.load();
    await flush();
    expect(parseRecent(sh.raw).map((e) => e.url)).toEqual([pub.url, art("a", 1).url]);
  });
  it("names a link once its title is known, without moving it", async () => {
    const s = new RecentStore({ shelf: shelf(null), now: () => 9 });
    await s.load();
    s.opened({ ...pub });
    s.opened({ ...art("a", 0) });
    let changes = 0;
    s.subscribe(() => changes++);
    s.retitle(pub.url, "Release notes");
    s.retitle(pub.url, "Release notes");
    s.retitle("https://nowhere/p/x", "X");
    expect(s.getState().entries.map((e) => e.title)).toEqual(["Artifact a", "Release notes"]);
    expect(changes).toBe(1);
  });
  it("keeps a title as short as others, whatever a page says it is", async () => {
    const sh = shelf(serializeRecent([art("a", 1, { title: "x".repeat(5000) })]));
    const s = new RecentStore({ shelf: sh, now: () => 9 });
    await s.load();
    s.opened({ ...pub, title: "y".repeat(5000) });
    const titles = () => s.getState().entries.map((e) => e.title);
    expect(titles()).toEqual(["y".repeat(200), "x".repeat(200)]);
    s.retitle(pub.url, "📌".repeat(5000));
    expect(titles()[0]).toBe("📌".repeat(200));
    s.retitle(pub.url, "ề".repeat(200));
    expect(titles()[0]).toBe("ề".repeat(200));
    await flush();
    expect(sh.raw!.length).toBeLessThan(1500);
  });
  it("starts empty when the shelf fails, and shows or hides the list", async () => {
    const s = new RecentStore({
      shelf: { read: () => Promise.reject(new Error("locked")), write: () => Promise.reject(new Error("full")) },
    });
    await s.load();
    s.opened({ ...pub });
    await flush();
    expect(s.getState().entries).toHaveLength(1);
    s.show(true);
    expect(s.getState().showing).toBe(true);
  });
});

it("gives only an artifact of a namesake its current address, and leaves every other entry as it was kept", () => {
  const list = [
    { id: "", name: "Home", url: "https://now.test:9090" },
    { id: "other", name: "Home", url: "https://now.test:8080" },
    { id: "work", name: "Work", url: "https://work.test" },
  ];
  expect(recentSource(art("a", 0), list).where).toBe("Home (now.test:9090)");
  const apart = art("a", 0, { source: "work", where: "Work" });
  expect(recentSource(apart, list)).toBe(apart);
  const gone = art("a", 0, { source: "gone" });
  expect(recentSource(gone, list)).toBe(gone);
  // A public page and a shared link say the address they were opened at, which no source's name replaces.
  expect(recentSource(pub, list)).toBe(pub);
  const link: RecentEntry = { ...pub, kind: "shared", source: "other" };
  expect(recentSource(link, list)).toBe(link);
});
