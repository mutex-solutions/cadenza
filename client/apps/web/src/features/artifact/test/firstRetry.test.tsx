/** A first read lost after the stream has already opened. Nothing changes on the server. */
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { fakeFetch, makeServices, renderWith, threadView, type Routes } from "../../../app/test/helpers.tsx";
import { Stream } from "../../../app/test/stream.ts";
import { useArtifactView } from "../useArtifactView.ts";
import { useRetryWhenBack } from "../useRetryWhenBack.ts";

function Page() {
  const { view, error, refresh } = useArtifactView("t1");
  useRetryWhenBack(!!error, refresh);
  return <button onClick={refresh}>{view?.thread.title ?? (error ? "Retry" : "Loading")}</button>;
}

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const path = "/api/v1/threads/t1";
const lost = () => {
  throw new TypeError("Failed to fetch");
};
const ok = { body: threadView("t1") };

async function open(read: Routes[string] = lost, otherSource = false) {
  vi.useFakeTimers();
  const stream = new Stream();
  const f = fakeFetch({
    "GET /api/v1/me": () => ({ body: { owner_id: "o_1", csrf: "test" } }),
    [`GET ${path}`]: read,
    [`POST ${path}/read`]: () => ({ body: {} }),
  });
  const fetch = vi.fn(f.fetch);
  const { services } = makeServices({}, { fetch, eventSource: () => stream as unknown as EventSource });
  if (otherSource) services.source = {} as NonNullable<typeof services.source>;
  const { sync } = services;
  await services.client.call("me");
  await sync.start();
  stream.emit("open");
  await tick(1000);
  expect(sync.getState().connection).toBe("live");
  f.calls.length = 0;
  const { unmount } = renderWith(<Page />, services);
  await tick(0);
  expect(screen.getByText("Retry")).toBeTruthy();
  return { sync, stream, unmount, fetch, calls: f.calls, reads: () => f.of("GET", path).length };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

it("asks only for the missing artifact, then stops once it shows", async () => {
  let first = true;
  const { sync, reads, calls } = await open(() => {
    if (first) {
      first = false;
      return lost();
    }
    return ok;
  });
  await tick(1999);
  expect(reads()).toBe(1);
  await tick(1);
  expect(reads()).toBe(2);
  expect(screen.getByText("Thread t1")).toBeTruthy();
  await tick(60000);
  expect(calls.filter((c) => c.method === "GET").map((c) => c.url)).toEqual([path, path]);
  sync.stop();
});

it("backs off and reaches the server even when the browser reports offline", async () => {
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  const { sync, reads, calls } = await open(vi.fn().mockImplementationOnce(lost).mockImplementationOnce(lost).mockReturnValue(ok));
  // Marking the result read is a separate write with its own offline check.
  vi.spyOn(sync, "markRead").mockResolvedValue(undefined);
  await tick(1999);
  expect(reads()).toBe(1);
  await tick(1);
  expect(reads()).toBe(2);
  await tick(3999);
  expect(reads()).toBe(2);
  await tick(1);
  expect(screen.getByText("Thread t1")).toBeTruthy();
  await tick(60000);
  expect(calls.filter((c) => c.method === "GET").map((c) => c.url)).toEqual([path, path, path]);
  sync.stop();
});

it("waits while hidden and resumes when visible even if the browser reports offline", async () => {
  const { sync, reads } = await open();
  const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  fireEvent(document, new Event("visibilitychange"));
  fireEvent(window, new Event("online"));
  await tick(10000);
  expect(reads()).toBe(1);
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  visibility.mockReturnValue("visible");
  fireEvent(document, new Event("visibilitychange"));
  await tick(0);
  expect(reads()).toBe(2);
  await tick(3999);
  expect(reads()).toBe(2);
  await tick(1);
  expect(reads()).toBe(3);
  sync.stop();
});

it("shares a held retry with the button and coming online", async () => {
  let answer!: () => void;
  const held = new Promise<typeof ok>((resolve) => {
    answer = () => resolve(ok);
  });
  const newer = { body: threadView("t1", { thread: { ...ok.body.thread, title: "Newer" } }) };
  const { sync, reads, stream } = await open(vi.fn().mockImplementationOnce(lost).mockReturnValueOnce(held).mockReturnValue(newer));
  fireEvent.click(screen.getByText("Retry"));
  fireEvent(window, new Event("online"));
  act(() => stream.emit("open"));
  await tick(8000);
  expect(reads()).toBe(2);
  answer();
  await tick(0);
  expect(screen.getByText("Thread t1")).toBeTruthy();
  // A stream reopening without replay still owes a copy newer than that held answer.
  await tick(1000);
  expect(screen.getByText("Newer")).toBeTruthy();
  expect(reads()).toBe(3);
  sync.stop();
});

it.each(["leave", "sign out"])("stops after %s", async (action) => {
  const { sync, unmount, reads } = await open();
  if (action === "leave") unmount();
  else {
    await act(() => sync.clear());
    await act(() => sync.start());
  }
  await tick(60000);
  expect(reads()).toBe(1);
  sync.stop();
});

it("honours the server's wait even when the browser comes online", async () => {
  const { sync, reads } = await open(() => ({
    status: 503,
    body: { error: { message: "wait", reason: "database_away", retry_after: 9 } },
  }));
  fireEvent(window, new Event("online"));
  await tick(8999);
  expect(reads()).toBe(1);
  await tick(1);
  expect(reads()).toBe(2);
  sync.stop();
});

it("remembers a reconnect while hidden until the artifact is visible", async () => {
  const { sync, reads, stream } = await open(vi.fn().mockImplementationOnce(lost).mockReturnValue(ok));
  const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  act(() => stream.emit("open"));
  await tick(5000);
  expect(reads()).toBe(1);
  visibility.mockReturnValue("visible");
  fireEvent(document, new Event("visibilitychange"));
  await tick(0);
  expect(reads()).toBe(2);
  sync.stop();
});

it("ends a held retry when the page closes", async () => {
  const { sync, reads, fetch, unmount } = await open(
    vi
      .fn()
      .mockImplementationOnce(lost)
      .mockReturnValue(new Promise(() => {})),
  );
  await tick(2000);
  expect(reads()).toBe(2);
  const signal = fetch.mock.calls.at(-1)?.[1]?.signal;
  expect(signal?.aborted).toBe(false);
  unmount();
  expect(signal?.aborted).toBe(true);
  sync.stop();
});

it("does not poll another source", async () => {
  const other = await open(lost, true);
  await tick(60000);
  expect(other.reads()).toBe(1);
  other.sync.stop();
});

it("does not poll an artifact the server says is gone", async () => {
  const gone = await open(() => ({ status: 404, body: { error: { kind: "not_found", message: "gone" } } }));
  await tick(60000);
  expect(gone.reads()).toBe(1);
  gone.sync.stop();
});
