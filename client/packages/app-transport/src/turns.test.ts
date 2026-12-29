import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createClient } from "./everyCall.ts";
import { fakeFetch } from "./test/fakes.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const wait = (seconds: number) => ({
  status: 429,
  body: { error: { kind: "rate_limited", message: "too many attempts", reason: "wait", retry_after: seconds } },
});

/** A server that takes changes again from a time on; what it took, in order. */
function server(openAt = Date.now() + 42_000) {
  const took: string[] = [];
  const f = fakeFetch(
    Object.fromEntries(
      ["a", "b"].flatMap((id) => [
        [
          `POST /api/v1/threads/${id}/status`,
          ({ body }: { body: unknown }) => {
            if (Date.now() < openAt) return wait(Math.ceil((openAt - Date.now()) / 1000));
            took.push(`${id} ${(body as { status: string }).status}`);
            return { body: {} };
          },
        ],
        [`DELETE /api/v1/artifacts/${id}`, () => ({ body: { restore_days: 7 } })],
      ]),
    ),
  );
  return { ...f, took };
}

const status = (id: string, s: string) => ["thread-status", { params: { id }, body: { status: s } }] as const;

it("sends a change again when the server takes one, without asking earlier", async () => {
  const s = server();
  const done = createClient({ fetch: s.fetch }).call(...status("a", "archived"));
  await vi.advanceTimersByTimeAsync(41_000);
  expect([s.calls.length, s.took]).toEqual([1, []]);
  await vi.advanceTimersByTimeAsync(1000);
  await expect(done).resolves.toEqual({});
  expect([s.calls.length, s.took]).toEqual([2, ["a archived"]]);
});

it("keeps an undo behind the change it undoes, and other artifacts out of that line", async () => {
  const s = server();
  const c = createClient({ fetch: s.fetch });
  const all = [c.call(...status("a", "archived"))];
  await vi.advanceTimersByTimeAsync(10_000);
  all.push(c.call(...status("a", "active")), c.call(...status("a", "archived")), c.call(...status("a", "active")));
  // Sent at once, refused, and then on its own time.
  all.push(c.call(...status("b", "archived")));
  await vi.advanceTimersByTimeAsync(0);
  expect(s.calls.length).toBe(2);
  await vi.advanceTimersByTimeAsync(32_000);
  await Promise.all(all);
  expect(s.took.filter((t) => t.startsWith("a"))).toEqual(["a archived", "a active", "a archived", "a active"]);
  expect(s.took).toContain("b archived");
  // Each artifact asked once too early.
  expect(s.calls.length).toBe(5 + 2);
});

it("loses none of 200 changes made at once", async () => {
  const openAt = Date.now() + 42_000;
  let left = 50;
  const took = new Set<string>();
  const fetch = (async (input: string) => {
    if (left-- > 0 || Date.now() >= openAt) {
      took.add(input);
      return new Response("{}");
    }
    return new Response(JSON.stringify(wait(42).body), { status: 429 });
  }) as unknown as typeof globalThis.fetch;
  const c = createClient({ fetch });
  const all = Array.from({ length: 200 }, (_, i) => c.call(...status(`t${i}`, "archived")));
  await vi.advanceTimersByTimeAsync(42_000);
  await Promise.all(all);
  expect(took.size).toBe(200);
});

it("tells any other refusal at once, also a limit that doesn't say the change can go again", async () => {
  const limited = { status: 429, body: { error: { kind: "rate_limited", message: "too many attempts", retry_after: 42 } } };
  const f = fakeFetch({ "POST /api/v1/threads/a/status": () => limited });
  await expect(createClient({ fetch: f.fetch }).call(...status("a", "archived"))).rejects.toMatchObject({ status: 429, retryAfter: 42 });
  expect(f.calls.length).toBe(1);
});

it("sends nothing for somebody who signed in meanwhile", async () => {
  const s = server();
  let session = "first";
  const c = createClient({ fetch: s.fetch, csrf: () => session });
  const done = expect(c.call(...status("a", "archived"))).rejects.toThrow("Someone else signed in, so nothing else will be sent.");
  await vi.advanceTimersByTimeAsync(10_000);
  session = "second";
  await vi.advanceTimersByTimeAsync(60_000);
  await done;
  expect(s.calls.length).toBe(1);
});

it("stops waiting when it is told to", async () => {
  const s = server();
  const stop = new AbortController();
  const [name, opts] = status("a", "archived");
  const done = expect(createClient({ fetch: s.fetch }).call(name, { ...opts, signal: stop.signal })).rejects.toMatchObject({
    name: "AbortError",
  });
  await vi.advanceTimersByTimeAsync(10_000);
  stop.abort();
  await done;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(s.calls.length).toBe(1);
});

it("gives up after a few tries and says what the server said", async () => {
  const f = fakeFetch({ "POST /api/v1/threads/a/status": () => wait(60) });
  const done = expect(createClient({ fetch: f.fetch }).call(...status("a", "archived"))).rejects.toMatchObject({ reason: "wait" });
  await vi.advanceTimersByTimeAsync(10 * 60_000);
  await done;
  expect(f.calls.length).toBe(6);
});
