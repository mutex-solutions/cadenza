// Hold the answer to a notification choice across a deadline or a change of account.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { ACCOUNT_KEY, SIGNED_IN } from "../kept.ts";
import { showsSending } from "../notificationShows.ts";

const base: NotificationSettings = {
  shows: "who",
  shows_rev: 5,
  private_titles: true,
  question: true,
  review: true,
  request: true,
  publish: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};
const tick = (ms = 0) => vi.advanceTimersByTimeAsync(ms);

beforeEach(() => {
  vi.useFakeTimers({ now: 0 });
  localStorage.setItem(ACCOUNT_KEY, "A");
});
afterEach(() => {
  vi.useRealTimers();
  localStorage.clear();
});

function start() {
  const requests: ReturnType<typeof Promise.withResolvers<Response>>[] = [];
  const sender = showsSending(
    createClient({
      fetch: () => {
        const gate = Promise.withResolvers<Response>();
        requests.push(gate);
        return gate.promise;
      },
    }),
  );
  const choice = sender.choose(base, "everything");
  return { sender, requests, choice };
}

it.each(["stalled body", "disconnect near the deadline"])("does not extend the change deadline for a %s", async (cause) => {
  const { requests, choice } = start();
  await tick();
  if (cause === "stalled body") {
    const headers = Response.json(base);
    vi.spyOn(headers, "text").mockReturnValue(new Promise<string>(() => {}));
    requests[0]!.resolve(headers);
  } else {
    await tick(59_500);
    requests[0]!.reject(new TypeError());
  }
  await tick(59_999 - Date.now());
  expect(requests).toHaveLength(1);
  await tick(1);
  expect(requests).toHaveLength(2);
  requests[1]!.resolve(Response.json(base));
  expect(await choice).toBe(false);
});

it.each([200, 409, 503])("a forgotten rollback's %i cannot settle an identical reduction after signing back in", async (status) => {
  const { sender, requests, choice } = start();
  await tick();
  requests[0]!.resolve(Response.json({ error: { kind: "internal", message: "failed" } }, { status: 503 }));
  await tick();
  expect(sender.kept()?.shows).toBe("who");
  sender.forget();
  const reduction = sender.choose({ ...base, shows: "everything" }, "who");
  const old = { ...base, shows: "nothing", shows_rev: 6 };
  requests[1]!.resolve(
    Response.json(
      status === 200 ? base : { error: { kind: "conflict", message: "changed", notifications: status === 409 ? old : undefined } },
      { status },
    ),
  );
  await choice;
  expect(sender.getState().said).toBeUndefined();
  expect(sender.getState().unsaved).toBeUndefined();
  expect(sender.kept()?.shows).toBe("who");
  await tick();
  requests[2]!.resolve(Response.json(base));
  expect(await reduction).toBe(true);
  expect(sender.kept()).toBeUndefined();
});

it.each([ACCOUNT_KEY, SIGNED_IN])("discards a reduction's answer after another tab changes %s", async (key) => {
  const reply = Promise.withResolvers<Response>();
  const sender = showsSending(createClient({ fetch: () => reply.promise }));
  const choice = sender.choose(base, "nothing");
  await tick();
  localStorage.setItem(key, "B");
  reply.resolve(Response.json({ ...base, shows: "nothing", shows_rev: 6 }));
  expect(await choice).toBe(false);
  expect(sender.getState().said).toBeUndefined();
});

async function signBackIn() {
  localStorage.setItem(SIGNED_IN, "first");
  const pending = start();
  await tick();
  expect(pending.sender.getState().trying).toBe("everything");
  localStorage.removeItem(SIGNED_IN);
  localStorage.setItem(SIGNED_IN, "second");
  return pending;
}

const rejected = () => Response.json({ error: { kind: "invalid", message: "refused" } }, { status: 400 });

it("shows Who again after the same account signs back in and the old Everything is refused", async () => {
  const { sender, requests, choice } = await signBackIn();
  requests[0]!.resolve(rejected());
  await tick(65_000);
  expect(await choice).toBe(false);
  expect(requests).toHaveLength(1);
  const { trying, busy, unsaved, said } = sender.getState();
  expect(trying ?? sender.kept()?.shows ?? sender.newest(base).shows).toBe("who");
  expect(busy).toBe(false);
  expect(unsaved).toBeUndefined();
  expect(said).toBeUndefined();
});

it("treats Everything picked again before the old answer as a new increase, not a kept reduction", async () => {
  const { sender, requests, choice } = await signBackIn();
  expect(sender.getState().trying).toBeUndefined();
  const newer = sender.choose(base, "everything");
  requests[0]!.resolve(rejected());
  await tick();
  expect(await choice).toBe(false);
  expect(sender.kept()).toBeUndefined();
  expect(sender.getState().trying).toBe("everything");
  requests[1]!.resolve(Response.json({ ...base, shows: "everything", shows_rev: 6 }));
  expect(await newer).toBe(true);
});

it("keeps a reduction picked after signing back in until its own answer", async () => {
  const { sender, requests, choice } = await signBackIn();
  const newer = sender.choose(base, "nothing");
  requests[0]!.resolve(rejected());
  await tick();
  expect(await choice).toBe(false);
  expect(sender.kept()?.shows).toBe("nothing");
  expect(sender.getState().busy).toBe(true);
  requests[1]!.resolve(Response.json({ ...base, shows: "nothing", shows_rev: 6 }));
  expect(await newer).toBe(true);
  expect(sender.kept()).toBeUndefined();
});

it("does not carry a waiting increase across a new sign-in", async () => {
  const reply = Promise.withResolvers<Response>();
  const fetch = vi.fn(() => reply.promise);
  const sender = showsSending(createClient({ fetch }));
  const less = sender.choose(base, "nothing");
  const more = sender.choose(base, "everything");
  await tick();
  localStorage.setItem(SIGNED_IN, "new");
  reply.resolve(Response.json({ ...base, shows: "nothing", shows_rev: 6 }));
  await Promise.all([less, more]);
  expect(fetch).toHaveBeenCalledOnce();
});
