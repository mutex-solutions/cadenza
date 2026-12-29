/** What the page asks of its servers when the browser says that it is online again. */
import { act, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { libItem, libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

const WORK = "https://work.example";

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  localStorage.clear();
  history.replaceState(null, "", "/");
  localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.example", name: "Work", url: WORK, addedAt: 1 }]));
  localStorage.setItem("cadenza.source-token.work.example", "ref1");
  localStorage.setItem("cadenza.source-account", "o");
});
afterEach(() => void vi.useRealTimers());

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const online = () => act(() => void window.dispatchEvent(new Event("online")));

/** The page with one other server, right after that was asked for its changes. */
async function opened() {
  let gone = false;
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false, web_sources: true } }),
    "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
    "GET /api/v1/library": () => libPage([libItem("t1", { title: "Early plan" })]),
    "GET /api/v1/shared": () => ({ body: { items: [] } }),
    "GET /api/v1/events": ({ url }) => {
      if (gone && url.startsWith(WORK)) throw new TypeError("Failed to fetch");
      return { body: { events: [], last: 1 } };
    },
    "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
  });
  renderWith(<App />, services);
  const asked = () => f.calls.filter((c) => c.url.startsWith(`${WORK}/api/v1/events`)).length;
  const status = () => services.sources.getState().sources[0]?.status;
  await screen.findByRole("region", { name: "Work" });
  // Its first answers are over once it is asked again after 5 s.
  while (asked() < 2) await pass(100);
  await pass(100);
  expect(status()).toBe("ok");
  return { asked, status, goes: (away: boolean) => void (gone = away), stop: () => services.sources.stop() };
}

it("asks a server that still counts as there at once, and says that it is away", async () => {
  const { asked, status, goes, stop } = await opened();
  const before = asked();
  goes(true);
  online();
  await pass(200);
  expect([asked() - before, status()]).toEqual([1, "offline"]);
  stop();
});

it("asks a server that was away at once, and says that it is back", async () => {
  const { status, goes, stop } = await opened();
  goes(true);
  online();
  await pass(3_000);
  expect(status()).toBe("offline");
  goes(false);
  online();
  await pass(1_000);
  expect(status()).toBe("ok");
  stop();
});

it("asks in one round when the browser says online several times", async () => {
  const { asked, goes, stop } = await opened();
  const before = asked();
  goes(true);
  for (let i = 0; i < 5; i++) {
    online();
    await pass(200);
  }
  expect(asked() - before).toBe(1);
  // The last of them may be the one that brought the network: they are asked once more.
  await pass(1_500);
  expect(asked() - before).toBe(2);
  await pass(3_000);
  expect(asked() - before).toBe(2);
  stop();
});
