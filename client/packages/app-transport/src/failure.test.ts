// Losing an answer is different from a refusal, and a busy source tells us when to ask again.
import { expect, it, vi } from "vitest";
import { createClient } from "./everyCall.ts";
import { memoryStorage } from "./storage.ts";
import { SyncEngine } from "./sync/SyncEngine.ts";
import { flush, installSyncTestClock } from "./sync/test/fakeEventSource.ts";

installSyncTestClock();

it("warns that an invitation might have gone through when the connection drops", async () => {
  const client = createClient({
    fetch: async () => {
      throw new TypeError("connection reset before response headers");
    },
  });
  await expect(client.call("invite-create", { body: { email: "person@example.org", role: "member" } })).rejects.toMatchObject({
    offline: true,
    message: expect.stringContaining("may have gone through"),
  });
});

it.each([false, true])("waits for Retry-After before polling the same source again (reconnect: %s)", async (reconnect) => {
  let calls = 0;
  const client = createClient({
    fetch: async () => {
      calls++;
      return new Response("busy", { status: 429, headers: { "Retry-After": "60" } });
    },
  });
  const sync = new SyncEngine({ client, storage: memoryStorage(), eventSource: null });
  await sync.start();
  await flush(30_000);
  if (reconnect) sync.reconnect();
  await flush(29_999);
  expect(sync.getState().error?.retryAfter).toBe(60);
  expect(calls).toBe(1);
  await flush(2);
  sync.stop();
  expect(calls).toBe(2);
});

it("spreads retries of two sources that failed together", async () => {
  const calls = [0, 0];
  const engines = calls.map((_, i) => {
    const client = createClient({
      fetch: async () => {
        calls[i] = calls[i]! + 1;
        throw new TypeError("offline");
      },
    });
    return new SyncEngine({ client, storage: memoryStorage(), eventSource: null });
  });
  const draw = vi.mocked(Math.random);
  try {
    for (const [i, sync] of engines.entries()) {
      draw.mockReturnValue(i * 0.9);
      await sync.start();
      await flush(0);
    }
    await flush(10_500);
    expect(calls).toEqual([2, 1]);
    await flush(2_000);
    expect(calls).toEqual([2, 2]);
  } finally {
    engines.forEach((sync) => sync.stop());
  }
});
