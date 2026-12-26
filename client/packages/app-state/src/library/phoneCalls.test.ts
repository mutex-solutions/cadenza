// Phone transport journeys: the polling source and stores, without a native UI.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createClient, memoryStorage, SyncEngine } from "@cadenza/app-transport";
import { fakeFetch, libraryItem, threadView } from "@cadenza/app-transport/test/fakes";
import { watchShareCopies } from "../sharing/watchCopies.ts";
import { heardFeatures } from "../serverFeatures.ts";
import { SettingsStore } from "../settings/store.ts";
import { watchSharing } from "../sharing/sharePeople.ts";
import { EMPTY_FILTER } from "./sourceFilter.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";

beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

const first = "GET library?sessions=true&limit=50";
const machines = "GET machines";
const open = "GET threads/a";
const read = "POST threads/a/read";
function phone(online = () => true) {
  const events: { seq: number; thread: string; kind: string; at: number }[] = [];
  let last = 0;
  const f = fakeFetch({
    "GET /api/v1/events": () => {
      if (!online()) throw new TypeError("offline");
      return { body: { events: events.splice(0), last } };
    },
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    "GET /api/v1/threads/a": () => ({ body: threadView("a") }),
    "POST /api/v1/threads/a/read": () => ({}),
    "POST /api/v1/questions/q/answer": () => ({ body: { reply: "r" } }),
    "POST /api/v1/replies": () => ({ body: { reply: "s" } }),
    "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
    "GET /api/v1/artifacts/a/copies": () => ({ body: { copies: [] } }),
    "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
    "GET /api/v1/artifacts/a/sharing": () => ({ body: { people: [], links: [] } }),
    "GET /api/v1/library": ({ url }) => ({
      body: url.includes("cursor=") ? { items: [libraryItem("b")], as_of: 1 } : { items: [libraryItem("a")], as_of: 1, next: "more" },
    }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/grants": () => ({ body: { grants: [] } }),
    "GET /api/v1/mutes": () => ({ body: { mutes: [] } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  });
  const client = createClient({ fetch: f.fetch, token: () => "phone", showsAuthors: "always" });
  heardFeatures(client);
  const source = { id: "home", name: "Home", url: "https://example.org", addedAt: 0 };
  const library = new SourcesLibraryStore({ connections: [{ client, source }] });
  const reload = () => void library.reload(source.id);
  const sync = new SyncEngine({ client, storage: memoryStorage(), eventSource: null, pollMs: 5000, onEvent: reload, onResync: reload });
  const check = (...expected: string[]) => {
    const calls = f.calls.splice(0).map((c) => `${c.method} ${c.url.slice(8)}`);
    expect(calls.sort()).toEqual(expected.sort());
  };
  const event = (kind: string) => events.push({ seq: ++last, thread: "a", kind, at: last });
  return { client, library, sync, check, event };
}

it("reads the first page, scrolls once and searches", async () => {
  const { library, check } = phone();
  await library.setFilter(EMPTY_FILTER);
  check(first, machines);
  await Promise.all([library.loadMore("home"), library.loadMore("home")]);
  check(first + "&cursor=more");
  await library.setFilter({ ...EMPTY_FILTER, q: "job" });
  check("GET library?q=job&limit=50", machines);
});
it("opens and reopens with a fresh read each time", async () => {
  const { sync, check } = phone();
  for (let i = 0; i < 2; i++) {
    await sync.openThread("a");
    await sync.markRead("a");
    check(open, read);
  }
});
it("answers and comments without repeating a completed refresh", async () => {
  const { sync, client, check } = phone();
  await sync.start();
  await vi.advanceTimersByTimeAsync(10);
  check("GET events?after=0&latest=true", "GET threads?ids=true");
  await client.call("answer", { params: { id: "q" }, body: { text: "Yes" } });
  await client.call("add-reply", { body: { kind: "comment", post_id: "p", text: "Good" } });
  sync.scheduleThread("a");
  await sync.refreshThread("a");
  await vi.advanceTimersByTimeAsync(200);
  sync.stop();
  check("POST questions/q/answer", "POST replies", open);
});
it("reads the library once for one poll of agent changes", async () => {
  const { sync, check, event } = phone();
  event("thread.created");
  await sync.start();
  await vi.advanceTimersByTimeAsync(200);
  check("GET events?after=0&latest=true", "GET threads?ids=true", first, machines);
  event("post.added");
  event("question.asked");
  event("thread.ready");
  await vi.advanceTimersByTimeAsync(5100);
  sync.stop();
  check("GET events?after=1", first, machines, "GET threads?ids=true");
});
it("opens Share and permissions, sharing the settings load", async () => {
  const { sync, client, check } = phone();
  const copies = new Promise<void>((resolve, reject) => {
    const watch = watchShareCopies(
      { client, id: "a", onChange: sync.onChange },
      {
        loaded: (data) => {
          watch.stop();
          if (data.share) resolve();
          else reject(new Error("missing sharing"));
        },
        failed: reject,
      },
    );
  });
  await copies;
  await new Promise<void>((resolve, reject) => {
    const watch = watchSharing(
      { client, id: "a", onChange: sync.onChange },
      {
        loaded: () => {
          watch.stop();
          resolve();
        },
        failed: reject,
      },
    );
  });
  const settings = new SettingsStore(client);
  await Promise.all([settings.load(), settings.load()]);
  check(
    "GET share-hosts",
    "GET artifacts/a/copies",
    "GET version",
    "GET artifacts/a/sharing",
    "GET access",
    machines,
    "GET sessions",
    "GET grants",
    "GET mutes",
    "GET access-requests",
    "GET library?also=readable&limit=200",
    "GET library?need=true&limit=200",
  );
});
it("polls an empty log without downloading the same inbox and stops in background", async () => {
  const { sync, check } = phone();
  await sync.start();
  await vi.advanceTimersByTimeAsync(10100);
  sync.stop();
  await vi.advanceTimersByTimeAsync(300000);
  check("GET events?after=0&latest=true", "GET threads?ids=true", "GET events?after=0&latest=true", "GET events?after=0&latest=true");
  await sync.start();
  await vi.advanceTimersByTimeAsync(10);
  check("GET events?after=0&latest=true", "GET threads?ids=true");
  await sync.clear();
  sync.reconnect();
  await vi.advanceTimersByTimeAsync(300000);
  check();
});

it("catches up once after an outage and leaves only one poll running", async () => {
  let online = true;
  const { sync, event, check } = phone(() => online);
  event("thread.created");
  await sync.start();
  await vi.advanceTimersByTimeAsync(10);
  check("GET events?after=0&latest=true", "GET threads?ids=true", first, machines);
  online = false;
  await vi.advanceTimersByTimeAsync(5000);
  expect(sync.getState().connection).toBe("offline");
  check("GET events?after=1");
  online = true;
  sync.reconnect();
  await vi.advanceTimersByTimeAsync(10);
  check("GET events?after=1", first, machines);
  await vi.advanceTimersByTimeAsync(10000);
  sync.stop();
  check("GET events?after=1", "GET events?after=1");
});
