import { describe, expect, it, vi } from "vitest";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { FileUrlCache, URL_MARGIN_MS } from "./fileUrls";
import { shouldMarkRead } from "./inbox";
import { findNotificationSource, navReducer, notificationTarget, sourceForNotification, type Screen } from "./nav";
import { photoName, photoSizes, preparePhoto } from "./photo";
import { htmlToText, textRuns } from "./text";

describe("FileUrlCache", () => {
  it("reuses links until shortly before they expire and shares requests in flight", async () => {
    let now = 0;
    const fetchUrl = vi.fn(async (sha: string) => ({
      url: `https://s3/${sha}?n=${fetchUrl.mock.calls.length}`,
      expires: 1,
      expires_in: 600,
    }));
    const c = new FileUrlCache(fetchUrl, () => now);
    const [a, b] = await Promise.all([c.get("x"), c.get("x")]);
    expect(a).toBe(b);
    expect(fetchUrl).toHaveBeenCalledTimes(1);
    now = 10 * 60_000 - URL_MARGIN_MS - 1;
    expect(await c.get("x")).toBe(a);
    now += 2;
    expect(await c.get("x")).not.toBe(a);
    expect(fetchUrl).toHaveBeenCalledTimes(2);
  });
  it("drops expired links when a different file is opened", async () => {
    let now = 0;
    const c = new FileUrlCache(
      async (url) => ({ url, expires: 1, expires_in: 120 }),
      () => now,
    );
    await Promise.all([c.get("a"), c.get("b"), c.get("c")]);
    now = 120_000;
    await c.get("d");
    expect(c["urls"].size).toBe(1);
  });
  it("evicts the oldest signed link after 128 files even if all are still fresh", async () => {
    const fetchUrl = vi.fn(async (url: string) => ({ url, expires: 1, expires_in: 120 }));
    const c = new FileUrlCache(fetchUrl, () => 0);
    for (let i = 0; i <= 128; i++) await c.get(String(i));
    fetchUrl.mockClear();
    await c.get("1");
    await c.get("0");
    expect(fetchUrl).toHaveBeenCalledTimes(1);
    expect(fetchUrl).toHaveBeenCalledWith("0", undefined, undefined);
  });
  it("keeps a link for each name a file downloads as", async () => {
    const fetchUrl = vi.fn(async (sha: string, name?: string) => ({
      url: `https://s3/${sha}?name=${name}`,
      expires: Date.now() + 3600_000,
    }));
    const c = new FileUrlCache(fetchUrl);
    expect(await c.get("x", "a.pdf")).toBe("https://s3/x?name=a.pdf");
    expect(await c.get("x", "b.pdf")).toBe("https://s3/x?name=b.pdf");
  });
  it("keeps the link of a file apart for each artifact it was asked through", async () => {
    const fetchUrl = vi.fn(async (sha: string, _name?: string, of?: string) => ({
      url: `https://s3/${of ?? "own"}/${sha}`,
      expires: Date.now() + 600_000,
    }));
    const c = new FileUrlCache(fetchUrl);
    expect(await c.get("x")).toBe("https://s3/own/x");
    expect(await c.get("x", undefined, "t_9")).toBe("https://s3/t_9/x");
  });
  it("doesn't use a link past its end when somebody sets the clock back", async () => {
    vi.useFakeTimers({ now: 1_000_000_000 });
    try {
      const fetchUrl = vi.fn(async (sha: string) => ({ url: `https://s3/${sha}`, expires: 1, expires_in: 600 }));
      const c = new FileUrlCache(fetchUrl);
      await c.get("x");
      vi.setSystemTime(0);
      vi.advanceTimersByTime(8 * 60_000);
      await c.get("x");
      expect(fetchUrl).toHaveBeenCalledTimes(1);
      vi.advanceTimersByTime(60_000);
      await c.get("x");
      expect(fetchUrl).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });
  it("does not cache failures", async () => {
    const fetchUrl = vi
      .fn()
      .mockRejectedValueOnce(new Error("down"))
      .mockResolvedValueOnce({ url: "u", expires: Date.now() + 3600_000 });
    const c = new FileUrlCache(fetchUrl);
    await expect(c.get("x")).rejects.toThrow("down");
    expect(await c.get("x")).toBe("u");
  });
});

describe("htmlToText", () => {
  it("keeps text, breaks blocks and decodes entities", () => {
    expect(htmlToText("<p>Keep <strong>promo</strong> &amp; total?</p><ul><li>a</li><li>b</li></ul>")).toBe(
      "Keep promo & total?\n• a\n• b",
    );
    expect(htmlToText("x<br>y &#128512; &#x41; &lt;b&gt;")).toBe("x\ny 😀 A <b>");
  });
  it("drops scripts and styles and leaves unknown entities alone", () => {
    expect(htmlToText("<script>alert(1)</script><style>p{}</style>ok &bogus; &#0;")).toBe("ok &bogus; &#0;");
  });
});

describe("textRuns", () => {
  it("keeps bold, italic, code and web links", () => {
    expect(
      textRuns('<p>Use <strong>the <em>new</em></strong> <code>a&lt;b</code>, see <a href="https://x.test/?a=1&amp;b=2">this</a>.</p>'),
    ).toEqual([
      { text: "Use " },
      { text: "the ", bold: true },
      { text: "new", bold: true, italic: true },
      { text: " " },
      { text: "a<b", code: true },
      { text: ", see " },
      { text: "this", url: "https://x.test/?a=1&b=2" },
      { text: "." },
    ]);
  });
  it("shows a link that leads nowhere on the web as text, and isn't misled by marks in the text", () => {
    expect(textRuns('<a href="javascript:x()">a</a><a href="/t/1">b</a>').some((r) => r.url)).toBe(false);
    expect(textRuns("\uE000x\uE001 &#xE000;&#57345;<b>y</b>")).toEqual([{ text: "x " }, { text: "y", bold: true }]);
  });
});

describe("photo", () => {
  it("sizes full images to 2560 px and previews to 640 px", () => {
    expect(photoSizes(4032, 3024)).toEqual({ full: { width: 2560, height: 1920 }, preview: { width: 640, height: 480 } });
    expect(photoSizes(500, 400)).toEqual({ full: { width: 500, height: 400 }, preview: { width: 500, height: 400 } });
  });
  it("names photos .webp and strips unsafe characters", () => {
    expect(photoName({ uri: "u", width: 1, height: 1, fileName: "IMG_2001.JPG" }, 0)).toBe("IMG_2001.webp");
    expect(photoName({ uri: "u", width: 1, height: 1, fileName: "a/b:c.png" }, 0)).toBe("a_b_c.webp");
    expect(photoName({ uri: "u", width: 1, height: 1 }, 1, 42)).toBe("photo-42-2.webp");
  });
  it("converts to WebP at quality 0.8 with a preview, ready for upload", async () => {
    const toWebP = vi.fn(async (uri: string, width: number, height: number) => ({ uri: `${uri}-${width}`, width, height }));
    const readBlob = vi.fn(async (uri: string) => new Blob([uri]));
    const sharpPNG = vi.fn();
    const sharp = vi.fn(async () => true);
    const photo = { uri: "file:///p.jpg", width: 3000, height: 3000, fileName: "p.jpg" };
    const item = await preparePhoto(photo, 0, { toWebP, sharpPNG, readBlob }, sharp);
    expect(sharp).not.toHaveBeenCalled();
    expect(toWebP.mock.calls).toEqual([
      ["file:///p.jpg", 2560, 2560, 0.8],
      ["file:///p.jpg", 640, 640, 0.8],
    ]);
    expect(item.name).toBe("p.webp");
    expect(item.type).toBe("image/webp");
    expect(await item.data.text()).toBe("file:///p.jpg-2560");
    expect(await item.preview!.text()).toBe("file:///p.jpg-640");
  });
});

describe("navigation", () => {
  const library: Screen = { name: "library" };
  it("pushes, pops (never the last screen) and resets", () => {
    let s = navReducer([library], { type: "push", screen: { name: "settings" } });
    expect(s).toEqual([library, { name: "settings" }]);
    s = navReducer(s, { type: "pop" });
    expect(s).toEqual([library]);
    expect(navReducer(s, { type: "pop" })).toBe(s);
    expect(navReducer(s, { type: "reset", screen: { name: "settings" } })).toEqual([{ name: "settings" }]);
  });
  it("replaces the screen on top, so Back goes where it went before", () => {
    const canvas: Screen = { name: "canvas", source: "home" };
    const moved: Screen = { name: "canvas", source: "work", draft: "d_1" };
    expect(navReducer([library, canvas], { type: "replace", screen: moved })).toEqual([library, moved]);
  });
  it("offers a screen where the person rests, and never over something they went into since", () => {
    const people = { handle: "" } as PeopleSettings;
    const name: Screen = { name: "your-name", source: "home", people, owner: false };
    const settings: Screen = { name: "settings" };
    const artifact: Screen = { name: "artifact", source: "home", id: "t_1" };
    expect(navReducer([library, settings], { type: "offer", screen: name })).toEqual([library, settings, name]);
    const licences: Screen = { name: "licences" };
    expect(navReducer([library, settings, licences], { type: "offer", screen: name })).toEqual([library, settings, licences, name]);
    for (const into of [artifact, { name: "add-source" } as Screen, { name: "canvas", source: "home" } as Screen]) {
      const s = [library, into];
      expect(navReducer(s, { type: "offer", screen: name })).toBe(s);
    }
    // The source signed out or removed meanwhile takes it away.
    expect(navReducer([library, name], { type: "gone", source: "home" })).toEqual([library]);
  });
  it("opens an artifact from a notification or link over the library, once", () => {
    const s = navReducer([library, { name: "settings" }], { type: "open", source: "home", id: "t_1" });
    expect(s).toEqual([library, { name: "artifact", source: "home", id: "t_1" }]);
    expect(navReducer(s, { type: "open", source: "home", id: "t_1" })).toBe(s);
    expect(navReducer(s, { type: "open", source: "mutex", id: "t_1" })).not.toBe(s);
    const at = { post: "p_1", place: { page: "plan" } };
    expect(navReducer(s, { type: "open", source: "home", id: "t_1", at })).toEqual([
      library,
      { name: "artifact", source: "home", id: "t_1", at },
    ]);
    // An earlier version on screen is not what a link to the artifact means.
    const earlier = navReducer([library], { type: "push", screen: { name: "artifact", source: "home", id: "t_1", version: 2 } });
    expect(navReducer(earlier, { type: "open", source: "home", id: "t_1" })).toEqual(s);
  });
  it.each([
    [{ url: "/t/t_81" }, { id: "t_81" }],
    [{ url: "/a/a_81" }, { id: "a_81" }],
    [{ url: "https://cz.example.com/a/t_81?x=1" }, { id: "t_81", origin: "https://cz.example.com" }],
    [
      { url: "/a/t_81", server: "https://cz.example.com" },
      { id: "t_81", origin: "https://cz.example.com" },
    ],
    [{ thread_id: "t_9" }, { id: "t_9" }],
    [
      { kind: "question", id: "t_7", badge: "2", server: "relay-server-id" },
      { id: "t_7", server: "relay-server-id" },
    ],
    [{ kind: "shared", id: "c_1", badge: "0" }, { shared: true }],
    [
      { kind: "shared", id: "c_1", server: "relay-server-id" },
      { shared: true, server: "relay-server-id" },
    ],
    [{ url: "/shared" }, { shared: true }],
    [{ kind: "device", badge: "1" }, { settings: true }],
    [
      { kind: "device", server: "relay-server-id" },
      { settings: true, server: "relay-server-id" },
    ],
    [{ url: "/settings" }, { settings: true }],
    [{ kind: "key", id: "kr_1", badge: "1" }, { key: "kr_1" }],
    [
      { kind: "key", id: "kr_1", server: "relay-server-id" },
      { key: "kr_1", server: "relay-server-id" },
    ],
    // Whatever else it says, it never opens an artifact.
    [{ kind: "key", id: "kr_1", url: "/a/t_1", thread_id: "t_1" }, { key: "kr_1" }],
    [{ kind: "key", url: "/a/t_1" }, null],
    [{ kind: "key", id: "kr_1", url: "/settings" }, { key: "kr_1" }],
    [{ kind: "key", url: "/settings" }, null],
    [{ url: "/machines" }, null],
    [{ thread_id: "../x" }, null],
    [null, null],
    ["t_1", null],
  ])("finds what notification data %j opens", (data, want) => {
    expect(notificationTarget(data)).toEqual(want);
  });

  it("opens the original for a relayed Share notification just as for a direct push", () => {
    const id = "t_abcdefghijklmnopqrstuvwxyz";
    const server = "relay-server-id";
    expect(notificationTarget({ kind: "shared", id, server })).toEqual(notificationTarget({ url: `/a/${id}`, thread_id: id, server }));
  });

  it("routes a relay notification to the source whose push route registered that relay server", () => {
    const home = { id: "home", url: "https://home.example.com" };
    const work = { id: "work", url: "https://work.example.com" };
    const servers = new Map([
      ["home", "relay-home"],
      ["work", "relay-work"],
    ]);
    expect(sourceForNotification([home, work], { id: "t_1", server: "relay-work" }, servers)).toBe(work);
    expect(sourceForNotification([home, work], { id: "t_1", origin: "https://home.example.com" }, servers)).toBe(home);
    expect(sourceForNotification([home, work], { id: "t_1", server: "relay-gone" }, servers)).toBeUndefined();
    expect(sourceForNotification([home, work], { id: "t_1" }, servers)).toBe(home);
  });

  describe("finding a tapped notification's source", () => {
    const home = { id: "home", url: "https://home.example.com" };
    const work = { id: "work", url: "https://work.example.com" };
    const never = () => new Promise<string | undefined>(() => undefined);
    const tap = { id: "t_1", server: "relay-work" };

    it("never guesses a source for a key request", async () => {
      const ids = { saved: async () => null, ask: async () => undefined };
      expect.soft(await findNotificationSource([home, work], { key: "kr_1" }, ids)).toBeUndefined();
      expect(await findNotificationSource([home], { key: "kr_1", server: "relay-work" }, ids)).toBeUndefined();
    });

    it("uses the saved relay ids without asking any source", async () => {
      const ask = vi.fn(never);
      const saved = async (s: typeof home) => ({ relayServer: `relay-${s.id}` });
      expect(await findNotificationSource([home, work], tap, { saved, ask })).toBe(work);
      expect(ask).not.toHaveBeenCalled();
    });

    it("asks sources with no saved id and does not wait for one that never answers", async () => {
      const saved = async () => ({});
      const ask = (s: typeof home) => (s.id === "work" ? Promise.resolve("relay-work") : never());
      expect(await findNotificationSource([home, work], tap, { saved, ask })).toBe(work);
    });

    it("falls back to the one source that sends this phone notifications", async () => {
      const saved = async (s: typeof home) => (s.id === "work" ? {} : null);
      const ask = () => Promise.reject(new Error("offline"));
      expect(await findNotificationSource([home, work], tap, { saved, ask })).toBe(work);
      expect(await findNotificationSource([home], tap, { saved: async () => null, ask })).toBe(home);
    });

    it("opens nothing when the push is from a relay server no source uses", async () => {
      const gone = { id: "t_1", server: "relay-gone" };
      const saved = async (s: typeof home) => ({ relayServer: `relay-${s.id}` });
      expect(await findNotificationSource([home, work], gone, { saved, ask: never })).toBeUndefined();
      // Not the only source either, nor the one registered source, once its relay id is known to be another.
      expect(await findNotificationSource([home], gone, { saved, ask: never })).toBeUndefined();
      const answers = (s: typeof home) => Promise.resolve(`relay-${s.id}`);
      expect(await findNotificationSource([home], gone, { saved: async () => null, ask: answers })).toBeUndefined();
      const registered = async (s: typeof home) => (s.id === "work" ? {} : null);
      expect(await findNotificationSource([home, work], gone, { saved: registered, ask: answers })).toBeUndefined();
    });

    it("stops waiting for sources that don't answer in time, and falls back as if they hadn't", async () => {
      const saved = async (s: typeof home) => (s.id === "work" ? {} : null);
      let enough = (): void => undefined;
      const wait = new Promise<void>((done) => (enough = done));
      const found = findNotificationSource([home, work], tap, { saved, ask: never, patience: () => wait });
      const first = await Promise.race([found, Promise.resolve("waiting")]);
      expect(first).toBe("waiting");
      enough();
      expect(await found).toBe(work);
    });

    it("needs no relay id for a push that names its source or none", async () => {
      const ids = { saved: vi.fn(async () => null), ask: vi.fn(never) };
      expect(await findNotificationSource([home, work], { id: "t_1", origin: work.url }, ids)).toBe(work);
      expect(await findNotificationSource([home, work], { id: "t_1" }, ids)).toBe(home);
      expect(ids.saved).not.toHaveBeenCalled();
    });
  });
  it("finds a source whose server moved from a notification naming either address", () => {
    const moved = { id: "old.example", url: "https://notes.example.com" };
    const list = [{ id: "home", url: "https://home.example.com" }, moved];
    expect(sourceForNotification(list, { id: "t_1", origin: "https://notes.example.com" }, new Map())).toBe(moved);
    expect(sourceForNotification(list, { id: "t_1", origin: "https://old.example" }, new Map())).toBe(moved);
  });
  it("finds the hosted source from a notification naming its host", () => {
    const hosted = { id: "cadenza.mutex.solutions", url: "https://cadenza.mutex.solutions" };
    const list = [{ id: "home", url: "https://home.example.com" }, hosted];
    expect(sourceForNotification(list, { id: "t_1", origin: "https://cadenza.mutex.solutions" }, new Map())).toBe(hosted);
  });
});

describe("reading", () => {
  it("marks a thread read once on open, then on each change, only while on screen", () => {
    const base = { loaded: true, unread: false, active: true, markedThisOpen: false };
    expect(shouldMarkRead(base)).toBe(true);
    expect(shouldMarkRead({ ...base, markedThisOpen: true })).toBe(false);
    expect(shouldMarkRead({ ...base, markedThisOpen: true, unread: true })).toBe(true);
    expect(shouldMarkRead({ ...base, unread: true, active: false })).toBe(false);
    expect(shouldMarkRead({ ...base, loaded: false })).toBe(false);
  });
});

it("a notification with a broken address opens nothing", () => {
  expect(notificationTarget({ url: "/a/%FF" })).toBeNull();
});

describe("FileUrlCache asked for a new link", () => {
  const link = (url: string) => ({ url, expires_at: "2099-01-01T00:00:00Z" }) as never;

  it("gives neither the one it remembers nor one nobody answers", async () => {
    const answers = [Promise.resolve(link("first")), new Promise<never>(() => undefined), Promise.resolve(link("third"))];
    const fetchUrl = vi.fn(() => answers.shift()!);
    const c = new FileUrlCache(fetchUrl, () => 0);
    expect(await c.get("a")).toBe("first");
    void c.get("a", undefined, undefined, true);
    expect(await c.get("a", undefined, undefined, true)).toBe("third");
    expect(fetchUrl).toHaveBeenCalledTimes(3);
  });

  it("keeps the request that came last for the others when an earlier one ends", async () => {
    let fail = () => undefined as void;
    const first = new Promise<never>((_, no) => (fail = () => no(new Error("late"))));
    const fetchUrl = vi
      .fn()
      .mockReturnValueOnce(first)
      .mockReturnValue(new Promise(() => undefined));
    const c = new FileUrlCache(fetchUrl, () => 0);
    const lost = c.get("a").catch(() => "lost");
    void c.get("a", undefined, undefined, true);
    fail();
    expect(await lost).toBe("lost");
    void c.get("a");
    expect(fetchUrl).toHaveBeenCalledTimes(2);
  });
});
