import { createClient, type Client } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import type { FileRef } from "@cadenza/app-transport/api";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DRAFT_REQUEST_WAIT_MS, DraftHold } from "./drafts.ts";
import type { DraftText } from "./draftTexts.ts";
import { moveDraft } from "./moveDraft.ts";

// The hashes of "the photo" and "the preview".
const PHOTO = "9acb1e6b0d0e9fe873511014ee51e316849382afa977bfc88b5cde256d89a349";
const PREVIEW = "17a8ee7cb6c65eca7afd5c418ab17419ed91f29bddb6bb2ea3b49621bd93d4a5";
const photo: FileRef = { sha256: PHOTO, size: 9, type: "image/webp", name: "photo-2.webp", preview_sha256: PREVIEW, width: 40, height: 30 };
const text: DraftText = { title: "Plan", body: "typed", files: [] };
const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });

interface Sent {
  id?: string;
  new_id?: string;
  title: string;
  body: string;
  files: FileRef[];
}

type Routes = Parameters<typeof fakeFetch>[0];

/** The source the canvas is in: it holds draft d_1 with the text "typed". */
function home(routes: Routes = {}) {
  const f = fakeFetch({
    "GET /api/v1/drafts/d_1": () => ({ body: { id: "d_1", ...text, revision: 1 } }),
    "DELETE /api/v1/drafts/d_1": () => ({ body: {} }),
    ...routes,
  });
  const client = createClient({ fetch: f.fetch });
  const dropped = () => f.calls.some((c) => c.method === "DELETE");
  return { client, calls: f.calls, dropped, hold: new DraftHold(client) };
}

/** Another source; each save gets the id the editor made up, unless the test answers. */
function work(answer?: (b: Sent, n: number) => ReturnType<Routes[string]> | undefined) {
  const saved: Sent[] = [];
  let refused = false;
  const dropped: string[] = [];
  const f = fakeFetch({
    "POST /api/v1/drafts": (c) => {
      const b = c.body as Sent;
      saved.push(b);
      const given = answer?.(b, saved.length);
      refused = !!given && "status" in given && (given.status ?? 200) >= 400;
      return given ?? { body: { id: b.id ?? b.new_id, updated_at: 1, revision: saved.length } };
    },
    "POST /api/v1/uploads": (c) => {
      const { files } = c.body as { files: FileRef[] };
      return {
        body: {
          uploads: files.map((x) => ({ sha256: x.sha256, url: `https://work/put/${x.name}`, method: "PUT", headers: {} })),
          existing: [],
        },
      };
    },
  });
  const routed = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const at = /\/api\/v1\/drafts\/(d_[a-z2-7]{26})/.exec(String(input))?.[1];
    if (!at) return f.fetch(input, init);
    if (init?.method === "DELETE") dropped.push(at);
    // What was refused isn't there: a conflict over a draft that is there means its first answer got lost.
    if (refused) return new Response(JSON.stringify(error(404, "not_found").body), { status: 404 });
    const last = saved.at(-1);
    return new Response(JSON.stringify(init?.method === "DELETE" ? {} : { ...last, id: at, revision: saved.length }));
  }) as typeof fetch;
  return { client: createClient({ fetch: routed }), fetch: routed, saved, dropped };
}

function move(from: { hold: DraftHold; client: Client }, to: Client, over: Partial<Parameters<typeof moveDraft>[0]> = {}) {
  const onArrived = vi.fn();
  return { onArrived, done: moveDraft({ hold: from.hold, text: () => text, from: from.client, to, onArrived, ...over }) };
}

afterEach(() => {
  vi.useRealTimers();
});

describe("moving a canvas to another source", () => {
  it("saves the text there before it drops the draft here", async () => {
    const from = home();
    await from.hold.open("d_1");
    let heldHere: boolean | undefined;
    const to = work(() => void (heldHere = !from.dropped()));
    const { done, onArrived } = move(from, to.client);
    const out = await done;
    expect(to.saved).toMatchObject([{ title: "Plan", body: "typed", files: [] }]);
    expect(out).toEqual({ id: to.saved[0]?.new_id, left: false });
    expect(heldHere).toBe(true);
    expect(from.dropped()).toBe(true);
    expect(onArrived).toHaveBeenCalledTimes(1);
  });

  it("sends nothing when nothing is written yet", async () => {
    const from = home();
    const to = work();
    const { done, onArrived } = move(from, to.client, { text: () => ({ title: " ", body: "", files: [] }) });
    expect(await done).toEqual({ id: undefined, left: false });
    expect(onArrived).toHaveBeenCalledTimes(1);
    expect(to.saved).toEqual([]);
    expect(from.calls).toEqual([]);
  });

  it("waits for the save on its way here, but not for ever", async () => {
    vi.useFakeTimers();
    const from = home();
    const to = work();
    const { done, onArrived } = move(from, to.client, { settle: () => new Promise(() => undefined) });
    const failed = expect(done).rejects.toThrow("Your text is still here");
    await vi.advanceTimersByTimeAsync(DRAFT_REQUEST_WAIT_MS);
    await failed;
    expect(to.saved).toEqual([]);
    expect(onArrived).not.toHaveBeenCalled();
  });

  it("keeps the draft here when the other source refuses", async () => {
    const from = home();
    await from.hold.open("d_1");
    const to = work(() => error(409, "conflict"));
    const { done, onArrived } = move(from, to.client);
    await expect(done).rejects.toThrow();
    expect(from.dropped()).toBe(false);
    expect(onArrived).not.toHaveBeenCalled();
  });

  it("says when a draft stays here, because it was changed somewhere else", async () => {
    const from = home();
    await from.hold.open("d_1");
    const changed = home({ "GET /api/v1/drafts/d_1": () => ({ body: { id: "d_1", ...text, body: "from the browser", revision: 2 } }) });
    const hold = new DraftHold(changed.client);
    Object.assign(hold, { id: "d_1", revision: 1, seen: text });
    const to = work();
    expect((await move({ hold, client: changed.client }, to.client).done).left).toBe(true);
    expect(changed.dropped()).toBe(false);
  });

  it("keeps the draft here when its server can't tell whether it was changed", async () => {
    const from = home({ "GET /api/v1/drafts/d_1": () => ({ body: { id: "d_1", ...text } }) });
    await from.hold.open("d_1");
    const { done, onArrived } = move(from, work().client);
    expect((await done).left).toBe(true);
    expect(onArrived).toHaveBeenCalledTimes(1);
    expect(from.dropped()).toBe(false);
  });

  it("drops what was saved here during the move, once that save has arrived", async () => {
    const drafts = new Set<string>();
    let arrive: () => void = () => undefined;
    const client = createClient({
      fetch: (async (input: RequestInfo | URL, init?: RequestInit) => {
        const at = /drafts\/(d_\w+)/.exec(String(input))?.[1];
        if (at) {
          const there = init?.method === "DELETE" ? drafts.delete(at) : drafts.has(at);
          return there ? Response.json({ id: at, ...text, revision: 1 }) : Response.json(error(404, "not_found").body, { status: 404 });
        }
        const { new_id: id = "" } = JSON.parse(String(init?.body)) as Sent;
        await new Promise<void>((r) => (arrive = r));
        drafts.add(id);
        return Response.json({ id, updated_at: 1, revision: 1 });
      }) as typeof fetch,
    });
    const hold = new DraftHold(client);
    let saving: Promise<void> | undefined;
    const to = work(() => void (saving = hold.save(text)));
    const { done, onArrived } = move({ hold, client }, to.client, { settle: async () => saving });
    let out: Awaited<typeof done> | undefined;
    void done.then((o) => (out = o));
    await vi.waitFor(() => expect(onArrived).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r));
    expect(out).toBeUndefined();
    arrive();
    expect((await done).left).toBe(false);
    expect([...drafts]).toEqual([]);
  });

  it("says a draft may stay here when a save on its way here never answers", async () => {
    vi.useFakeTimers();
    let saves = 0;
    const { done, onArrived } = move(home(), work().client, {
      settle: () => (saves++ ? new Promise(() => undefined) : Promise.resolve()),
    });
    await vi.waitFor(() => expect(onArrived).toHaveBeenCalledTimes(1));
    await vi.advanceTimersByTimeAsync(DRAFT_REQUEST_WAIT_MS);
    expect((await done).left).toBe(true);
  });

  it("saves again what was typed while it was on its way", async () => {
    let now = text;
    const to = work((_, n) => void (n === 1 && (now = { ...text, body: "typed more" })));
    await move(home(), to.client, { text: () => now }).done;
    expect(to.saved.map((s) => s.body)).toEqual(["typed", "typed more"]);
    expect(to.saved[1]?.id).toBe(to.saved[0]?.new_id);
  });

  it("gives up on a source that never answers, and takes back a save that arrives late", async () => {
    vi.useFakeTimers();
    const from = home();
    let arrive: () => void = () => undefined;
    const to = work((b) => new Promise((r) => (arrive = () => r({ body: { id: b.new_id, updated_at: 1, revision: 1 } }))));
    const { done } = move(from, to.client);
    const failed = expect(done).rejects.toThrow(/didn't respond/);
    await vi.advanceTimersByTimeAsync(DRAFT_REQUEST_WAIT_MS);
    await failed;
    expect(to.dropped).toEqual([]);
    arrive();
    await vi.waitFor(() => expect(to.dropped).toEqual([to.saved[0]?.new_id]));
  });

  it("takes back a copy that arrived when what was added since can't follow", async () => {
    const from = home();
    await from.hold.open("d_1");
    let now = text;
    const to = work((_, n) => void (n === 1 && (now = { ...text, files: [photo] })));
    const { done } = move(from, to.client, { text: () => now });
    await expect(done).rejects.toThrow();
    await vi.waitFor(() => expect(to.dropped).toEqual([to.saved[0]?.new_id]));
    expect(from.dropped()).toBe(false);
  });

  it("leaves its copy on a server that can't tell whether it was changed", async () => {
    let now = text;
    const to = work((b, n) => {
      if (n === 1) now = { ...text, body: "typed more" };
      return n === 1 ? { body: { id: b.new_id, updated_at: 1 } } : error(500, "internal");
    });
    const looked = vi.fn();
    const old = createClient({
      fetch: async (input, init) => {
        const res = await to.fetch(input, init);
        if ((init?.method ?? "GET") !== "GET" || !/drafts\/d_/.test(String(input))) return res;
        looked();
        return Response.json({ id: to.saved[0]?.new_id, ...now });
      },
    });
    await expect(move(home(), old, { text: () => now }).done).rejects.toThrow();
    // Before the second save, and before it would take the copy back.
    await vi.waitFor(() => expect(looked).toHaveBeenCalledTimes(2));
    await new Promise((r) => setTimeout(r));
    expect(to.dropped).toEqual([]);
  });

  it("stops when the editor closes before the text is there", async () => {
    const from = home();
    await from.hold.open("d_1");
    const ctl = new AbortController();
    const to = work(() => {
      ctl.abort();
      return new Promise(() => undefined);
    });
    const { done, onArrived } = move(from, to.client, { signal: ctl.signal });
    await expect(done).rejects.toThrow(/closed/);
    expect(onArrived).not.toHaveBeenCalled();
    expect(from.dropped()).toBe(false);
  });
});

describe("moving the attached files", () => {
  const withPhoto = { ...text, body: "![](photo-2.webp)", files: [photo] };

  /** The file stores of both sources: what was read here and put there. */
  function stores(status = 200, bytes: Record<string, string> = {}) {
    const held: Record<string, string> = { "https://home/photo": "the photo", "https://home/preview": "the preview", ...bytes };
    const read: string[] = [];
    const put: string[] = [];
    const fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (init?.method === "PUT") put.push(url);
      else read.push(url);
      return new Response(held[url] ?? "", { status });
    }) as typeof globalThis.fetch;
    return { read, put, fetch };
  }
  const links = {
    [`GET /api/v1/files/${PHOTO}`]: () => ({ body: { url: "https://home/photo", expires: 1 } }),
    [`GET /api/v1/files/${PREVIEW}`]: () => ({ body: { url: "https://home/preview", expires: 1 } }),
  };

  it("copies each file with its preview, under the name the text uses", async () => {
    const s = stores();
    const to = work();
    await move(home(links), to.client, { text: () => withPhoto, fetch: s.fetch }).done;
    expect(s.read).toEqual(["https://home/photo", "https://home/preview"]);
    expect(s.put.sort()).toEqual(["https://work/put/photo-2.preview.webp", "https://work/put/photo-2.webp"]);
    expect(to.saved[0]?.files).toEqual([photo]);
  });

  /** Moves from a source at `at` whose photo is at `url`, and says what was asked for. */
  async function photoAt(at: string, url: string, { to, links_at }: { to?: string; links_at?: object } = {}) {
    const version = () => ({ body: { features: [], links_at } });
    const f = fakeFetch({
      ...links,
      "GET /api/v1/version": version,
      [`GET /api/v1/files/${PHOTO}`]: () => ({ body: { url, expires: 1 } }),
    });
    const client = createClient({ baseUrl: at, fetch: (u, init) => f.fetch(String(u).replace(at, ""), init) });
    const s = stores(200, { [to ?? url]: "the photo" });
    const fetch: typeof globalThis.fetch = async (input, init) => {
      const res = await s.fetch(input, init);
      return to && String(input) === url ? new Response(null, { status: 302, headers: { location: to } }) : res;
    };
    const only = { ...withPhoto, files: [{ ...photo, preview_sha256: undefined }] };
    const { done } = move({ hold: new DraftHold(client), client }, work().client, { text: () => only, fetch });
    const failed = await done.then(
      () => "",
      (e: Error) => e.message,
    );
    return { ...s, failed };
  }

  it.each([
    ["https://home.example", "https://files.example/photo"],
    ["https://home.example", "https://home.example/files/photo"],
    ["http://192.168.1.5:8080", "http://192.168.1.5:8080/files/photo"],
    ["http://192.168.1.5:8080", "http://192.168.1.9:9000/photo"],
    ["http://127.0.0.1:8080", "http://localhost:9000/photo"],
    // A proxy adds https, and the server behind it doesn't know.
    ["https://home.example", "http://home.example/files/photo"],
    ["https://home.example", "http://home.example:8080/files/photo"],
  ])("reads a file of %s at %s", async (at, url) => {
    expect((await photoAt(at, url)).read).toEqual([url]);
  });

  it.each([
    ["https://home.example", "http://192.168.1.1/admin"],
    ["https://home.example", "http://files.example/photo"],
    ["https://home.example", "https://127.0.0.1/photo"],
    ["https://home.example", "https://me:secret@files.example/photo"],
    ["http://192.168.1.5:8080", "http://127.0.0.1:8080/photo"],
    ["http://192.168.1.5:8080", "http://[::1]/photo"],
    ["http://192.168.1.5:8080", "file:///data/photo"],
    ["http://192.168.1.5:8080", "data:text/plain,photo"],
    ["http://192.168.1.5:8080", "javascript:1"],
    ["http://192.168.1.5:8080", "nowhere"],
  ])("asks nothing for a file of %s said to be at %s", async (at, url) => {
    const s = await photoAt(at, url);
    expect(s.read).toEqual([]);
    expect(s.failed).toBe("Couldn't read photo-2.webp. Try again.");
  });

  it("follows a link that is sent on only to where the source has files", async () => {
    const at = "https://home.example";
    const away = await photoAt(at, "https://files.example/photo", { to: "http://192.168.1.1/admin" });
    expect([away.read, away.put]).toEqual([["https://files.example/photo"], []]);
    expect(away.failed).toBe("Couldn't read photo-2.webp. Try again.");
    const near = await photoAt(at, "http://home.example/photo", { to: `${at}/photo` });
    expect(near.read).toEqual(["http://home.example/photo", `${at}/photo`]);
    expect(near.failed).toBe("");
  });

  it("reads files only where a source that says so has them", async () => {
    const links_at = { files: ["http://files.example"], pages: [] };
    expect((await photoAt("https://home.example", "http://files.example/photo", { links_at })).read).toHaveLength(1);
    expect((await photoAt("https://home.example", "https://other.example/photo", { links_at })).read).toEqual([]);
  });

  it.each(["photo", "preview"])("moves nothing when the %s comes with other bytes", async (what) => {
    const from = home(links);
    await from.hold.open("d_1");
    const to = work();
    const { fetch } = stores(200, { [`https://home/${what}`]: "the ph" });
    const { done, onArrived } = move(from, to.client, { text: () => withPhoto, fetch });
    await expect(done).rejects.toThrow("photo-2.webp didn't arrive whole. Try again.");
    expect(to.saved).toEqual([]);
    expect(onArrived).not.toHaveBeenCalled();
    expect(from.dropped()).toBe(false);
  });

  it("gives up on a file that never comes, and ends its download", async () => {
    vi.useFakeTimers();
    const from = home(links);
    const to = work();
    let signal: AbortSignal | null | undefined;
    const fetch: typeof globalThis.fetch = (_, init) => {
      signal = init?.signal;
      return new Promise(() => undefined);
    };
    const { done } = move(from, to.client, { text: () => withPhoto, fetch });
    const failed = expect(done).rejects.toThrow("Copying photo-2.webp took too long");
    await vi.advanceTimersByTimeAsync(DRAFT_REQUEST_WAIT_MS + 1);
    await failed;
    expect(signal?.aborted).toBe(true);
    expect(to.saved).toEqual([]);
    expect(from.dropped()).toBe(false);
  });

  it("goes on sending a file for as long as the upload itself does", async () => {
    vi.useFakeTimers();
    const s = stores();
    let sending = false;
    const fetch: typeof globalThis.fetch = (input, init) => {
      if (init?.method !== "PUT") return s.fetch(input, init);
      sending = true;
      return new Promise(() => undefined);
    };
    const from = home(links);
    let error: unknown;
    void move(from, work().client, { text: () => withPhoto, fetch }).done.catch((e: unknown) => (error = e));
    // Hashing the file takes real time.
    await vi.waitFor(() => expect(sending).toBe(true));
    await vi.advanceTimersByTimeAsync(2 * DRAFT_REQUEST_WAIT_MS);
    expect(error).toBeUndefined();
    await vi.advanceTimersByTimeAsync(2 * 60_000);
    expect(String(error)).toContain("too slow or was lost");
    expect(from.dropped()).toBe(false);
  });

  it("gives a big file longer than a small one", async () => {
    vi.useFakeTimers();
    const big = { ...withPhoto, files: [{ ...photo, size: 25_000_000 }] };
    let ended = false;
    void move(home(links), work().client, { text: () => big, fetch: () => new Promise(() => undefined) }).done.catch(() => (ended = true));
    await vi.advanceTimersByTimeAsync(8 * 60_000);
    expect(ended).toBe(false);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(ended).toBe(true);
  });

  it("moves nothing when a file can't be read", async () => {
    const from = home(links);
    const to = work();
    const { done } = move(from, to.client, { text: () => withPhoto, fetch: stores(403).fetch });
    await expect(done).rejects.toThrow("Couldn't read photo-2.webp. Try again.");
    expect(to.saved).toEqual([]);
    expect(from.dropped()).toBe(false);
  });
});
