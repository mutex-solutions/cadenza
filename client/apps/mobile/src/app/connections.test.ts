import { afterEach, describe, expect, it, vi, type Mock } from "vitest";
import { HOSTED_URL, RecentStore, artifactOpened, heardFeatures, whenHeard } from "@cadenza/app-state";
import { keysKnown } from "@cadenza/app-state/keys/switch";
import { enablePushNotifications, ensurePushRegistration } from "../lib/pushRegistration";
import { fileOrigins } from "../lib/fileOrigins";
import { arriving } from "../test/arriving";
import { fakeDisk } from "../test/disk";
import { phoneAnswer } from "../test/phoneAnswer";
import { sendsOnTo } from "../test/sendsOnTo";
import { connect, type ConnectDeps } from "./connections";

const deps = (): ConnectDeps => ({
  token: () => ({ kind: "password", token: "t" }),
  saveToken: async () => undefined,
  onSignedOut: () => undefined,
  onOwn: () => undefined,
  onChange: () => undefined,
  onResync: () => undefined,
  disk: () => fakeDisk(),
});

function stubFetch(): string[] {
  const urls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      urls.push(String(input));
      return new Response(JSON.stringify({ mode: "public" }), { status: 200, headers: { "Content-Type": "application/json" } });
    }),
  );
  return urls;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("connect", () => {
  it("calls the hosted service at its address", async () => {
    const urls = stubFetch();
    const conn = connect({ id: "cadenza.mutex.solutions", name: "Mutex", url: HOSTED_URL, addedAt: 1 }, deps());
    await conn.client.call("version");
    expect(urls).toHaveLength(1);
    expect(urls[0]).toMatch(/^https:\/\/cadenza\.mutex\.solutions\/api\/v1\//);
    expect(conn.source.url).toBe(HOSTED_URL);
  });

  it("calls any other server at its own address", async () => {
    const urls = stubFetch();
    const conn = connect({ id: "home.example.com", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
    await conn.client.call("version");
    expect(urls[0]).toMatch(/^https:\/\/home\.example\.com\/api\/v1\//);
  });
});

describe("a connection of somebody who left", () => {
  /** Ana's connection, and what a server that knows both was asked, as whom. */
  function ana() {
    const now = { person: 1, token: "ana" };
    const [asked, out]: [string[], string[]] = [[], []];
    let answer = (_path: string): unknown => ({});
    vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
      const path = new URL(at).pathname.replace("/api/v1/", "");
      asked.push(`${path} ${new Headers(init?.headers).get("Authorization") ?? ""}`.trim());
      const body = answer(path);
      return body instanceof Response ? body : Response.json(body);
    });
    const conn = connect(
      { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 },
      {
        ...deps(),
        token: () => ({ kind: "password", token: now.token }),
        person: () => now.person,
        onSignedOut: () => out.push("signed out"),
      },
    );
    return { conn, now, asked, out, answers: (f: typeof answer) => (answer = f) };
  }

  it("sends nothing as the next person, and signs them out of nothing", async () => {
    const { conn, now, asked, out, answers } = ana();
    answers(() => Response.json({ error: { kind: "unauthorized", message: "sign in" } }, { status: 401 }));
    Object.assign(now, { person: 2, token: "ben" });
    await expect(conn.client.call("me")).rejects.toThrow();
    await expect(conn.client.call("star", { params: { id: "a1" } })).rejects.toThrow();
    expect(conn.client.authHeaders()).toEqual({});
    expect(asked).toEqual([]);
    expect(out).toEqual([]);
  });

  it("registers this phone for nobody when the next person signs in halfway", async () => {
    const { conn, now, asked, answers } = ana();
    const saved = { deviceId: "d1", route: "fcm" as const };
    answers((path) => {
      if (path === "devices") Object.assign(now, { person: 2, token: "ben" });
      return path === "devices" ? { devices: [] } : { items: [], providers: ["fcm"], device_id: "d2" };
    });
    const devices = {
      ...{ get: async () => saved, set: async () => undefined, clear: async () => undefined, forget: async () => undefined },
      ...{ wanted: async () => false, paused: async () => false, pause: async () => undefined, still: () => true, queue: {} },
    };
    const phone = { now: () => 1, os: "android" as const, hasExpoProject: false, deviceName: "Phone", fetch: globalThis.fetch };
    const allowed = { askPermission: async () => undefined, hasPermission: async () => true, nativeToken: async () => "native" };
    await expect(ensurePushRegistration({ client: conn.client, devices, ...phone, ...allowed })).rejects.toThrow();
    expect(asked).toEqual(["devices Bearer ana"]);
  });

  it("goes on when the same person signed in again, as an open note does", async () => {
    const { conn, now, asked } = ana();
    now.token = "ana again";
    await conn.client.call("me");
    expect(asked).toEqual(["me Bearer ana again"]);
  });
});

it("takes no file link to the phone itself from another server", async () => {
  const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
  let url = "http://localhost:9000/x";
  vi.stubGlobal("fetch", async () => Response.json({ url, expires: 9e12 }));
  await expect(conn.files.get("ab")).rejects.toThrow("Couldn't get the file");
  url = "https://files.example/x";
  expect(await conn.files.get("ab")).toBe(url);
});

it("takes files and pictures only from where a source says they are", async () => {
  const disk = fakeDisk({});
  const url = `https://other.example/${"a".repeat(64)}`;
  const its = `https://files.example/${"b".repeat(64)}`;
  disk.remote[url] = disk.remote[its] = "abc";
  let given = url;
  const links_at = { files: ["https://files.example"], pages: [] };
  vi.stubGlobal("fetch", async (at: string) =>
    at === its ? phoneAnswer(["abc"]) : Response.json(at.endsWith("/version") ? { links_at } : { url: given, expires: 9e12 }),
  );
  const source = { id: "home", name: "Home", url: "https://named.example.com", addedAt: 1 };
  const conn = connect(source, { ...deps(), disk: () => disk });
  const hints = (sha: string) => ({ [sha]: { type: "image/png", size: 3 } });
  // Kept for reading offline, shown, and a row's picture.
  await conn.files.keep(hints("c".repeat(64)));
  await expect(conn.files.get("ab")).rejects.toThrow("Couldn't get the file");
  await expect(conn.thumbs.loads(url)).rejects.toThrow();
  expect([...disk.files.keys()]).toEqual([]);
  given = its;
  await conn.files.keep(hints("c".repeat(64)));
  await conn.thumbs.loads(its);
  await vi.waitFor(() => expect([...disk.files.keys()]).toContain(`t-${"b".repeat(64)}`));
  expect([...disk.files.keys()].sort()).toEqual([`f-${"c".repeat(64)}`, `t-${"b".repeat(64)}`]);
  expect(fileOrigins(source.url)).toEqual(["https://files.example"]);
});

it("shows and keeps a file from where its link is sent on to, and none from outside its source", async () => {
  const disk = fakeDisk({});
  const sha = "d".repeat(64);
  const link = `https://sent-on.example.com/blob/${sha}`;
  let to = `https://files.sent-on.example/${sha}`;
  disk.remote[to] = disk.remote["http://127.0.0.1:9000/x"] = "abc";
  const links_at = { files: ["https://files.sent-on.example"], pages: [] };
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    if (at === link)
      return init?.redirect === "manual" ? new Response(null, { status: 302, headers: { location: to } }) : new Response("x");
    if (at === to) return phoneAnswer(["abc"]);
    return Response.json(at.endsWith("/version") ? { links_at } : { url: link, expires: 9e12 });
  });
  const source = { id: "sent", name: "Home", url: "https://sent-on.example.com", addedAt: 1 };
  const open = () => connect(source, { ...deps(), disk: () => disk });
  const conn = open();
  expect(await conn.files.get(sha)).toBe(to);
  // Read by the app itself: nothing follows the link again by itself.
  expect(await conn.thumbs.loads(link)).toBe(`data:image/webp;base64,${btoa("abc")}`);
  await conn.files.keep({ [sha]: { type: "image/png", size: 3 } });
  await vi.waitFor(() => expect(disk.files.get(`t-${sha}`)).toBe("abc"));
  expect(disk.downloads).toEqual([to]);
  expect(fileOrigins(source.url)).toEqual(["https://files.sent-on.example"]);
  to = "http://127.0.0.1:9000/x";
  await disk.clear();
  const again = open();
  await expect(again.files.get(sha)).rejects.toThrow("Couldn't get the file");
  await expect(again.thumbs.loads(link)).rejects.toThrow();
  await again.files.keep({ [sha]: { type: "image/png", size: 3 } });
  expect(disk.downloads).toHaveLength(1);
});

it("asks how big a file is only at its source's own places, also when the link leads elsewhere the second time", async () => {
  const [link, away] = ["https://sized.example.com/blob/x", "http://127.0.0.1:9000/x"];
  const asked: string[] = [];
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    if (at !== link && at !== away) return Response.json({ url: link, expires: 9e12 });
    asked.push(at);
    // The first asking is for where the file is.
    if (asked.length === 1) return new Response("x");
    if (init?.redirect !== "manual") asked.push(away);
    return new Response(null, { status: 302, headers: { location: away } });
  });
  // The phone's other way to ask goes where an answer sends it.
  vi.stubGlobal("XMLHttpRequest", sendsOnTo(asked, away));
  const conn = connect({ id: "sized", name: "Home", url: "https://sized.example.com", addedAt: 1 }, deps());
  await conn.files.keep({ ["e".repeat(64)]: { type: "image/png" } });
  expect(asked).toEqual([link, link]);
});

it("tells the screens what a source says when a change asks first whether it is back", async () => {
  vi.stubGlobal("fetch", async () => Promise.reject(new TypeError("Failed to fetch")));
  const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
  try {
    await conn.sync.start();
    await vi.waitFor(() => expect(conn.sync.getState().connection).toBe("offline"));
    const heard = vi.fn();
    whenHeard(conn.client, heard);
    vi.stubGlobal("fetch", async () => Response.json({ features: ["share"] }));
    await conn.client.call("star", { params: { id: "a1" } });
    expect(heard.mock.calls).toEqual([[["share"]]]);
  } finally {
    conn.sync.stop();
  }
});

describe("an artifact others write in", () => {
  it("forgets the missing artifact on this phone", async () => {
    const recent = new RecentStore({ shelf: { read: () => null, write: () => undefined } });
    await recent.load();
    const source = { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 };
    recent.opened(artifactOpened({ source: source.id, origin: source.url, where: source.name, id: "t1", title: "Plan" }));
    vi.stubGlobal("fetch", async () => Response.json({ error: { kind: "not_found", message: "Gone" } }, { status: 404 }));
    const conn = connect(source, { ...deps(), recent });
    await expect(conn.sync.openThread("t1")).rejects.toThrow("Gone");
    expect(recent.getState().entries).toHaveLength(0);
  });

  it("drops kept files and previews after an artifact is not found, even after restart", async () => {
    const a = "a".repeat(64),
      b = "b".repeat(64),
      c = "c".repeat(64);
    const disk = fakeDisk({ [`f-${c}`]: "unrelated" });
    const source = { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 };
    const open = () => connect(source, { ...deps(), disk: () => disk });
    const hints = { [a]: { of: "t1", type: "image/png", size: 3, preview: b }, [b]: { of: "t1", type: "image/webp", size: 3 } };
    disk.remote["https://home.example.com/file"] = "abc";
    vi.stubGlobal("fetch", async (url: string) =>
      String(url).endsWith("/threads/t1")
        ? Response.json({ error: { kind: "not_found", message: "Gone" } }, { status: 404 })
        : Response.json({ url: "https://home.example.com/file", expires_at: 4000000000000 }),
    );
    await open().files.keep(hints);
    expect(disk.files.size).toBe(3);
    const conn = open();
    await expect(conn.sync.refreshThread("t1")).rejects.toThrow("Gone");
    await conn.files.notKept(hints);
    expect([...disk.files.keys()]).toEqual([`f-${c}`]);
  });

  it("the app asks for drawings and keeps showing who wrote what", async () => {
    const headers: Record<string, string>[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_: unknown, init?: RequestInit) => {
        headers.push(init?.headers as Record<string, string>);
        return new Response(JSON.stringify({ posts: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
      }),
    );
    const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
    await conn.client.call("thread-view", { params: { id: "t1" } });
    await conn.client.call("library", { query: {} });
    expect(headers[0]).toMatchObject({ "Cadenza-App-Shows": "authors,drawings" });
    expect(headers[1]).toMatchObject({ "Cadenza-App-Shows": "drawings" });
  });
});

/** The first versions of two notes, of which this phone wrote the first; and whose the library is told they are. */
const keptNotes = [
  { seq: 2, kind: "draft.changed", ref: "d1", thread: "a1", at: 1 },
  { seq: 3, kind: "draft.changed", ref: "d2", thread: "a2", at: 1 },
];
const onlyTheFirst = [
  ["a1", "a1"],
  ["a2", undefined],
];
const whose = (onChange: Mock) => onChange.mock.calls.map(([, , e, own]) => [(e as { thread: string }).thread, own as unknown]);

describe("a note written on this phone", () => {
  it("is named to the library when it is kept, and when the source kept it by itself", async () => {
    vi.useFakeTimers();
    let events: object[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = new URL(String(input)).pathname;
        const body = path.endsWith("/events")
          ? { events, last: 1 + events.length }
          : path.endsWith("/publish")
            ? { artifact_id: "a1", post_id: "p1", version: 1 }
            : { id: "d1", revision: 1, threads: [] };
        return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
      }),
    );
    const onOwn = vi.fn();
    const onChange = vi.fn();
    const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, { ...deps(), onOwn, onChange });
    try {
      await conn.sync.start();
      await conn.client.call("draft-save", { body: { title: "Note", body: "", files: [], revision: 0 } });
      await conn.client.call("draft-publish", { params: { id: "d1" }, query: { keep: true } });
      expect(onOwn.mock.calls).toEqual([["home", "a1"]]);
      events = keptNotes;
      await vi.advanceTimersByTimeAsync(5100);
      expect(whose(onChange)).toEqual(onlyTheFirst);
    } finally {
      conn.sync.stop();
      vi.useRealTimers();
    }
  });
});

it("knows a note written just before the app was closed when its first version comes, and nobody else's", async () => {
  vi.useFakeTimers();
  let events: object[] = [];
  vi.stubGlobal("fetch", async (at: string) =>
    Response.json(new URL(at).pathname.endsWith("/events") ? { events, last: 1 + events.length } : { id: "d1", revision: 1, threads: [] }),
  );
  const disk = fakeDisk();
  const onChange = vi.fn();
  const open = () =>
    connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, { ...deps(), onChange, disk: () => disk });
  await open().client.call("draft-save", { body: { title: "Note", body: "", files: [], revision: 0 } });
  const conn = open();
  try {
    await conn.sync.start();
    events = keptNotes;
    await vi.advanceTimersByTimeAsync(5100);
    expect(whose(onChange)).toEqual(onlyTheFirst);
  } finally {
    conn.sync.stop();
    vi.useRealTimers();
  }
});

it("takes the first poll before reading lists and follows the next change without a startup reload", async () => {
  vi.useFakeTimers();
  let last = 7;
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (url: string) => {
    const { pathname, search } = new URL(url);
    calls.push(pathname.slice(8) + search);
    if (pathname.endsWith("/events")) {
      const events = search === "?after=7" ? [{ seq: last, kind: "post.added", thread: "t", at: 1 }] : [];
      return Response.json({ events, last });
    }
    return Response.json({ threads: [], items: [] });
  });
  const onResync = vi.fn();
  const onChange = vi.fn();
  const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, { ...deps(), onResync, onChange });
  try {
    await Promise.all([conn.sync.start(), conn.client.call("library", { query: {} })]);
    await vi.advanceTimersByTimeAsync(1);
    expect(onResync).not.toHaveBeenCalled();
    expect(calls[0]).toBe("events?after=0&latest=true");
    expect(calls.sort()).toEqual(["events?after=0&latest=true", "library", "threads?ids=true"]);
    last++;
    await vi.advanceTimersByTimeAsync(5000);
    expect(onChange).toHaveBeenCalledWith("home", "post.added", expect.objectContaining({ seq: 8 }), undefined);
  } finally {
    conn.sync.stop();
    vi.useRealTimers();
  }
});

describe("a source that was away", () => {
  it("has its library reloaded when changes were missed, not for its first load", async () => {
    vi.useFakeTimers();
    let last = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = new URL(String(input)).pathname;
        const body = path.endsWith("/events") ? { events: [], last } : { threads: [] };
        return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
      }),
    );
    const onResync = vi.fn();
    const conn = connect({ id: "home.example.com", name: "Home", url: "https://home.example.com", addedAt: 1 }, { ...deps(), onResync });
    try {
      await conn.sync.start();
      await vi.advanceTimersByTimeAsync(5100);
      expect(onResync).not.toHaveBeenCalled();

      // The first artifact arrives between two polls: no change is listed, only a newer number.
      last = 1;
      await vi.advanceTimersByTimeAsync(5000);
      expect(onResync).toHaveBeenCalledWith("home.example.com");
    } finally {
      conn.sync.stop();
      vi.useRealTimers();
    }
  });
});

describe("the viewer's script", () => {
  it("keeps the checked script from a phone download", async () => {
    const script = "window.CadenzaViewerLazy = {}";
    const { res, piece, end } = arriving({ "Content-Type": "text/javascript" });
    vi.stubGlobal("fetch", async () => res);
    const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
    const part = conn.viewer.part("chart");
    await new Promise((r) => setTimeout(r, 0));
    piece(script);
    end();
    expect(await part).toBe(script);
  });

  it("lets a viewer part keep moving and stops it only when progress stops", async () => {
    vi.useFakeTimers();
    const { res, piece } = arriving({ "Content-Type": "text/javascript" });
    let signal: AbortSignal | null | undefined;
    vi.stubGlobal("fetch", async (_: string, init?: RequestInit) => ((signal = init?.signal), res));
    try {
      const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
      const done = vi.fn();
      void conn.viewer.part("chart").then(done);
      for (let i = 0; i < 3; i++) {
        await vi.advanceTimersByTimeAsync(90_000);
        piece("x");
        expect(done).not.toHaveBeenCalled();
      }
      expect(signal?.aborted).toBe(false);
      await vi.advanceTimersByTimeAsync(120_000);
      expect(signal?.aborted).toBe(true);
      expect(done).toHaveBeenCalledWith(undefined);
    } finally {
      vi.useRealTimers();
    }
  });

  it("allows a fresh request after the viewer body stalls past two minutes", async () => {
    vi.useFakeTimers();
    const fetch = vi.fn(async () => ({
      ok: true,
      headers: new Headers({ "Content-Type": "text/javascript" }),
      text: () => new Promise<string>(() => undefined),
    }));
    vi.stubGlobal("fetch", fetch);
    try {
      const conn = connect({ id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
      void conn.viewer.part("chart");
      await vi.advanceTimersByTimeAsync(120_001);
      void conn.viewer.part("chart");
      await vi.advanceTimersByTimeAsync(0);
      expect(fetch).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("is given up on after two minutes without an answer", async () => {
    vi.useFakeTimers();
    const fetch = vi.fn(() => new Promise<Response>(() => undefined));
    vi.stubGlobal("fetch", fetch);
    try {
      const conn = connect({ id: "home.example.com", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
      const done = vi.fn();
      void conn.viewer.part("chart").then(done);
      await vi.advanceTimersByTimeAsync(119_999);
      expect(done).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      expect(done).toHaveBeenCalledWith(undefined);
      expect(fetch).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("a change made while the source is known to be away", () => {
  const source = { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 };
  const star = (conn: ReturnType<typeof connect>) => conn.client.call("star", { params: { id: "t1" } });

  /** The app has seen that the source is away. */
  const noticed = async (conn: ReturnType<typeof connect>) => {
    void conn.sync.start();
    await vi.waitFor(() => expect(conn.sync.getState().connection).toBe("offline"));
  };

  /** A phone whose connection is gone, or back. */
  function network() {
    const net = { down: false, sent: [] as string[] };
    vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
      if (net.down) throw new TypeError("fetch failed");
      net.sent.push(`${init?.method ?? "GET"} ${new URL(String(input)).pathname}`);
      return Response.json({ events: [], last: 1, threads: [] });
    });
    return net;
  }

  it("is not sent, and doesn't say that it may have gone through", async () => {
    const net = network();
    net.down = true;
    const conn = connect(source, deps());
    try {
      await noticed(conn);
      await expect(star(conn)).rejects.toMatchObject({
        offline: true,
        neverSent: true,
        message: "No connection to the server. Nothing was sent.",
      });
      await expect(conn.client.call("answer", { params: { id: "q1" }, body: { choice: "yes" } })).rejects.toMatchObject({
        fix: "Your words are kept here.",
      });
    } finally {
      conn.sync.stop();
    }
  });

  it("omits keys when the last check before sending a device registration takes them back", async () => {
    const net = network();
    net.down = true;
    const conn = connect(source, deps());
    try {
      await noticed(conn);
      heardFeatures(conn.client, ["agent-keys-v3"]);
      let checks = 0;
      const sent: unknown[] = [];
      vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
        const path = new URL(String(input)).pathname;
        if (path.endsWith("/version")) return Response.json({ features: ++checks === 1 ? ["agent-keys-v3"] : [] });
        if (path.endsWith("/devices") && init?.method === "POST") {
          sent.push({ offered: keysKnown(conn.client, source.url), body: JSON.parse(String(init.body)) });
          return Response.json({ device_id: "d" });
        }
        return Response.json({ providers: ["fcm"] });
      });
      const save = vi.fn(async () => undefined);
      const registered = await enablePushNotifications({
        client: conn.client,
        devices: {
          get: async () => null,
          set: save,
          clear: async () => undefined,
          forget: async () => undefined,
          wanted: async () => false,
          paused: async () => false,
          pause: async () => undefined,
          still: () => true,
          queue: {},
        },
        now: () => 1,
        os: "android",
        hasExpoProject: false,
        deviceName: "Phone",
        fetch,
        askPermission: async () => undefined,
        hasPermission: async () => true,
        nativeToken: async () => "token",
      });
      expect(save).toHaveBeenCalledWith(registered);
      expect({ sent, saved: registered.keys }).toEqual({
        sent: [{ offered: false, body: { provider: "fcm", token: "token", name: "Phone" } }],
        saved: undefined,
      });
    } finally {
      conn.sync.stop();
    }
  });

  it("goes out once when the source is back before the app noticed", async () => {
    const net = network();
    net.down = true;
    const conn = connect(source, deps());
    try {
      await noticed(conn);
      net.down = false;
      net.sent = [];
      await star(conn);
      expect(net.sent.filter((s) => !s.startsWith("GET"))).toHaveLength(1);
    } finally {
      conn.sync.stop();
    }
  });

  it("ends the line that the source can't be reached once it gives its library", async () => {
    const net = network();
    net.down = true;
    const conn = connect(source, deps());
    try {
      await noticed(conn);
      net.down = false;
      await conn.client.call("library", {});
      expect(conn.sync.getState().connection).not.toBe("offline");
      await vi.waitFor(() => expect(conn.sync.getState().connection).toBe("polling"));
    } finally {
      conn.sync.stop();
    }
  });

  it("ends the line that the source can't be reached once a send is confirmed", async () => {
    const net = network();
    net.down = true;
    const conn = connect(source, deps());
    try {
      await noticed(conn);
      net.down = false;
      await conn.client.call("answer", { params: { id: "q1" }, body: { choice: "River" } });
      expect(conn.sync.getState().connection).not.toBe("offline");
      await vi.waitFor(() => expect(conn.sync.getState().connection).toBe("polling"));
    } finally {
      conn.sync.stop();
    }
  });

  it("still says that it may have gone through when the connection goes as it is sent", async () => {
    const net = network();
    const conn = connect(source, deps());
    try {
      await conn.sync.start();
      net.down = true;
      await expect(star(conn)).rejects.toMatchObject({ message: expect.stringContaining("may have gone through") });
    } finally {
      conn.sync.stop();
    }
  });
});
