// A device whose clock is wrong, against a server of today and one that says only until when something lasts.
import type { DeviceRequestOutput } from "@cadenza/app-transport/api";
import { afterEach, describe, expect, it, vi } from "vitest";

const MIN = 60_000;
const DAY = 24 * 60 * MIN;
const SERVER = Date.UTC(2026, 11, 29, 12);
const URL_A = "https://a.test";

/** What the server gets and answers: its own time stands in every answer. */
async function device(off: number, answers: Record<string, unknown>) {
  vi.useFakeTimers({ now: SERVER + off });
  vi.resetModules();
  const [transport, state] = [await import("@cadenza/app-transport"), await import("./index.ts")];
  const start = performance.now();
  const serverTime = () => SERVER + performance.now() - start;
  const bodies: Record<string, unknown>[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    bodies.push(init?.body ? JSON.parse(init.body as string) : {});
    const path = new URL(String(input)).pathname;
    const out = Object.entries(answers).find(([p]) => path.endsWith(p))?.[1] ?? {};
    const body = typeof out === "function" ? out() : out;
    return new Response(JSON.stringify(body), { headers: { Date: new Date(serverTime()).toUTCString() } });
  });
  const client = transport.createClient({ baseUrl: URL_A, token: () => "t", fetch: fetch as typeof globalThis.fetch });
  await client.call("me");
  bodies.length = 0;
  return { ...state, client, fetch: fetch as typeof globalThis.fetch, bodies, serverTime };
}

afterEach(() => vi.useRealTimers());

const OFF = [-DAY, -15 * MIN, 15 * MIN, DAY];

describe.each(OFF)("a device whose clock is %d ms off", (off) => {
  it.each([{ expires_in: 600 }, {}])("connects with a code the server just made (%j)", async (lasts) => {
    let polls = 0;
    const poll = () => (++polls < 3 ? { status: "pending" } : { status: "approved", token: "tok", device_id: "d1" });
    const d = await device(off, {
      "/poll": poll,
      "/requests": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: SERVER + 10 * MIN, ...lasts },
    });
    const req: DeviceRequestOutput = await d.requestApproval(d.client, { name: "Pixel" });
    const signedIn = d.waitForApproval(d.client, req);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(await signedIn).toMatchObject({ token: "tok" });
  });

  it("stops waiting after the ten minutes, also when somebody sets the clock right meanwhile", async () => {
    const d = await device(off, { "/poll": { status: "pending" } });
    let ended = 0;
    const start = d.serverTime();
    d.waitForApproval(d.client, { request_id: "r1", code: "", secret: "", expires: 0, expires_in: 600 }).catch(
      () => (ended = d.serverTime()),
    );
    if (off > 0) vi.setSystemTime(SERVER);
    await vi.advanceTimersByTimeAsync(11 * MIN);
    expect(Math.round((ended - start) / MIN)).toBe(10);
  });

  it.each([{ expires_in: 900 }, {}])("renews a token just before the server ends it (%j)", async (lasts) => {
    const d = await device(off, { "/token": { access_token: "a", refresh_token: "r", expires: SERVER + 15 * MIN, ...lasts } });
    const t = await d.refreshTokens(d.fetch, URL_A, "r0");
    expect(d.needsRefresh(t, Date.now())).toBe(false);
    vi.advanceTimersByTime(13 * MIN);
    expect(d.needsRefresh(t, Date.now())).toBe(false);
    vi.advanceTimersByTime(MIN + 1000);
    expect(d.needsRefresh(t, Date.now())).toBe(true);
  });

  it("sends the end of an invitation, a link and a page in days, and to an older server by its own time", async () => {
    const d = await device(off, { "/links": { id: "sl1", state: "open", address: "https://a.test/l/x" }, "/copies": { id: "sc1" } });
    await new d.LinkMaker(d.client).make("t1", { role: "view", days: 1, onePerson: false, name: "" });
    await new d.Publisher(d.client).publish("t1", { hostId: "h1", name: "", days: 1, sync: false });
    for (const body of d.bodies) {
      expect(body.ends_in_days).toBe(1);
      expect(Math.abs((body.ends_at as number) - SERVER - DAY)).toBeLessThan(MIN);
    }
    expect(d.bodies).toHaveLength(2);
  });

  it("invites somebody by email for 30 days, also on a server that takes no end after them", async () => {
    const d = await device(off, { "/people": {} });
    const people = new d.PeopleList(d.readRecipient);
    people.type("mai@example.com,");
    await d.giveOriginal(d.client, people, { id: "t1", choices: { role: "view", days: 0 }, line: new d.NameLine(d.client) });
    const [body] = d.bodies.filter((b) => b.to === "mai@example.com");
    expect(body?.ends_in_days).toBe(30);
    // What the older server asks: 30 days from its own time, and at most a day too short.
    expect(body?.ends_at).toBeLessThanOrEqual(d.serverTime() + 30 * DAY);
    expect(body?.ends_at).toBeGreaterThan(d.serverTime() + 29 * DAY);
  });
});

describe.each(OFF)("on a device whose clock is %d ms off, what the server says when", (off) => {
  it("shows what is open as open until the server's end of it", async () => {
    const d = await device(off, {});
    const ends = SERVER + 10 * MIN;
    const link = { id: "sl1", artifact_id: "t1", role: "view", state: "open", created_at: SERVER, ends_at: ends };
    const page = { audience: "public", state: "public", created_at: SERVER, ends_at: ends } as never;
    const row = { public: true, public_until: ends } as never;
    const ask = { artifact_id: "t1", status: "open", created_at: SERVER, expires_at: ends } as never;
    const says = () => [
      d.shareLinkState(link) === "active",
      d.pageState(page) === "active",
      d.rowFacts(row, { now: Date.now() }).see?.icon === "globe",
      d.openRequestsFor([ask], "t1").length === 1,
    ];
    expect(says()).toEqual([true, true, true, true]);
    expect(d.endLine(ends)).toBe("Expires within an hour");
    vi.advanceTimersByTime(10 * MIN);
    expect(says()).toEqual([false, false, false, false]);
  });

  it("knows a computer that was here a minute ago as online", async () => {
    const d = await device(off, {});
    const at = (ago: number) => d.machineLine({ last_seen_at: SERVER - ago } as never, 1);
    expect([at(MIN), at(10 * MIN)]).toEqual(["1 session · online", "1 session · seen 10 min ago"]);
  });
});

it("waits no longer than the server asked when somebody sets the clock back", async () => {
  const { SaveRetries } = await import("./retry.ts");
  const { ApiError } = await import("@cadenza/app-transport");
  const retries = new SaveRetries();
  retries.failed(new ApiError("rate_limited", "", 429, undefined, undefined, { retryAfter: 42 }), SERVER);
  expect(retries.pause(800, SERVER - DAY)).toBe(42_000);
});
