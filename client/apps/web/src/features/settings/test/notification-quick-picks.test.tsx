// What notifications show, picked again before the server has answered: the newest pick shows at once and goes out last.
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { sendKeptShows, showsSending } from "../../../app/notificationShows.ts";
import { renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { aServer, radio, services, type Server } from "./showsServer.ts";

const LABEL = { nothing: "No names", who: "Who and where", everything: "Everything" };
type Shows = keyof typeof LABEL;
const NEN: Shows[] = ["nothing", "everything", "nothing"];
const ENE: Shows[] = ["everything", "nothing", "everything"];
const BACK = "Not saved. Try again.";
const saving = () => screen.queryByText("Saving…");

const pass = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));
const after = (ms: number) => new Promise<void>((done) => setTimeout(done, ms));
/** One request: how long it takes to the server, and how long its answer takes back. */
const trip = (there: number, back: number) => async (take: () => object) => {
  await after(there);
  const answer = take();
  await after(back);
  return answer;
};
const lost = async () => Promise.reject(new TypeError("Failed to fetch"));

async function open(server: Server) {
  const own = services(server);
  const page = renderWith(<SettingsPage params={{ "*": "notifications" }} />, own);
  await vi.waitFor(async () => {
    await pass();
    expect(radio("Everything").disabled).toBe(false);
  });
  return { ...page, client: own.client };
}
function press(shows: Shows) {
  fireEvent.click(radio(LABEL[shows]));
  expect.soft(radio(LABEL[shows]).checked, `${shows} shows at once`).toBe(true);
}
function endsOn(server: Server, shows: Shows) {
  expect(server.now.shows).toBe(shows);
  expect(radio(LABEL[shows]).checked).toBe(true);
  expect(radio(LABEL[shows]).closest("fieldset")?.getAttribute("aria-busy")).toBe("false");
}

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  localStorage.setItem("cadenza.account", "o_1");
  vi.stubGlobal("caches", { open: async () => undefined, delete: async () => true, has: async () => false });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("Settings → Notifications: three quick picks of what shows", () => {
  for (const picks of [NEN, ENE])
    for (const ms of [0, 100, 400])
      it(`${picks.join(", ")}, answered after ${ms} ms: ends on the last`, async () => {
        const server = aServer("who");
        server.next = Array.from({ length: 4 }, () => trip(ms / 2, ms / 2));
        await open(server);
        for (const shows of picks) {
          press(shows);
          await pass(ms / 10);
          expect.soft(radio(LABEL[shows]).checked, `${shows} stays`).toBe(true);
        }
        await pass(2000);
        endsOn(server, picks[2]!);
        expect(screen.queryByText(/^Not saved/)).toBeNull();
      });

  it.each([
    ["the first answer comes last", NEN, [trip(0, 900), trip(0, 50)]],
    ["the first request comes last", NEN, [trip(900, 0), trip(0, 50)]],
    ["the first answer comes last", ENE, [trip(0, 900), trip(0, 50)]],
    ["the first request comes last", ENE, [trip(900, 0), trip(0, 50)]],
  ])("%s (%j): the button stays, and the last pick holds", async (_, picks, trips) => {
    const server = aServer("who");
    server.next = trips;
    await open(server);
    picks.forEach(press);
    for (let i = 0; i < 20; i++) {
      await pass(100);
      expect(radio(LABEL[picks[2]!]).checked).toBe(true);
    }
    endsOn(server, picks[2]!);
    expect(screen.queryByText(/^Not saved/)).toBeNull();
  });

  it("a pick to show more says Saving… while it waits and while it is sent, and only then stands as saved", async () => {
    const server = aServer("who");
    server.next = [trip(100, 100), trip(100, 100)];
    await open(server);
    expect(saving()).toBeNull();
    press("nothing");
    expect(saving(), "less is shown as before").toBeNull();
    await pass(50);
    press("everything");
    expect(saving()?.getAttribute("role")).toBe("status");
    for (let ms = 50; ms < 400; ms += 50) {
      expect.soft(saving(), `${ms} ms`).not.toBeNull();
      expect.soft(screen.queryByText("Notifications show everything")).toBeNull();
      await pass(50);
    }
    await pass(50);
    expect(saving()).toBeNull();
    expect(screen.getByText("Notifications show everything")).toBeTruthy();
    expect(server.sent).toEqual([
      { shows: "nothing", shows_rev: 5 },
      { shows: "everything", shows_rev: 6 },
    ]);
  });

  it("a pick to show more that can't be saved goes from Saving… to not saved", async () => {
    const server = aServer("who");
    server.next = [lost];
    await open(server);
    press("everything");
    expect(saving()).not.toBeNull();
    await pass(2000);
    expect(saving()).toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(BACK);
    endsOn(server, "who");
  });

  it("a newer pick to show less ends Saving…", async () => {
    const server = aServer("who");
    server.next = [trip(100, 100), trip(100, 100)];
    await open(server);
    press("everything");
    expect(saving()).not.toBeNull();
    press("nothing");
    expect(saving()).toBeNull();
    await pass(2000);
    endsOn(server, "nothing");
  });

  it("does not send a pick that a newer one has overtaken", async () => {
    const server = aServer("who");
    server.next = [trip(100, 100)];
    await open(server);
    NEN.forEach(press);
    await pass(2000);
    expect(server.sent.map((c) => c.shows)).toEqual(["nothing", "nothing"]);
  });

  it("No names, Everything, Who and where: the last is more than the server has, so it waits too", async () => {
    const server = aServer("who");
    server.next = [trip(100, 100)];
    await open(server);
    (["nothing", "everything", "who"] as const).forEach(press);
    await pass(2000);
    endsOn(server, "who");
    expect(screen.queryByText(/^Not saved/)).toBeNull();
  });

  it("the server is away for the first two: the last goes out when it answers again", async () => {
    const server = aServer("who");
    server.next = [lost, lost];
    await open(server);
    ENE.forEach(press);
    await pass(2000);
    endsOn(server, "everything");
    expect(screen.queryByText(/^Not saved/)).toBeNull();
  });

  it("the server is away for all of No names, Everything, No names: No names waits, and says so", async () => {
    const server = aServer("who");
    server.next = [lost, lost];
    const { client } = await open(server);
    NEN.forEach(press);
    await pass();
    expect(screen.getByRole("alert").textContent).toMatch(/^Not saved on the server yet/);
    expect(radio("No names").checked).toBe(true);
    await act(async () => void (await showsSending(client).resend()));
    endsOn(server, "nothing");
    expect(screen.queryByText(/^Not saved/)).toBeNull();
  });

  it("the last can't be saved: only that is said, and the button goes back to No names", async () => {
    const server = aServer("who");
    server.next = [trip(100, 100), trip(100, 100), () => ({ status: 400, body: { error: { kind: "invalid", message: "no" } } })];
    await open(server);
    ENE.forEach(press);
    await pass(100);
    expect(screen.queryByRole("alert")).toBeNull();
    await pass(2000);
    expect(server.sent.map((c) => c.shows)).toEqual(ENE);
    expect(screen.getByRole("alert").textContent).toBe(BACK);
    endsOn(server, "nothing");
  });

  it("says nothing about an older pick that failed while a newer one waits", async () => {
    const server = aServer("everything");
    server.next = [
      async () => {
        await after(100);
        return lost();
      },
      trip(100, 100),
    ];
    await open(server);
    press("nothing");
    press("everything");
    await pass(150);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(radio("Everything").checked).toBe(true);
    await pass(2000);
    endsOn(server, "everything");
  });

  it("reloaded while Everything waits: No names, which was sent, holds", async () => {
    const server = aServer("who");
    server.next = [() => new Promise<object>(() => {})];
    const page = await open(server);
    press("nothing");
    press("everything");
    page.unmount();
    const again = await open(server);
    expect(radio("No names").checked).toBe(true);
    const stop = sendKeptShows(again.client);
    await pass(100);
    stop();
    endsOn(server, "nothing");
    expect(server.sent.map((c) => c.shows)).toEqual(["nothing", "nothing"]);
  });

  it("another tab's No names in between is newer than Everything picked on what this tab showed", async () => {
    const server = aServer("who");
    const other = showsSending(services(server).client);
    const before = server.now;
    server.next = [trip(50, 200), trip(100, 200), trip(10, 10)];
    await open(server);
    press("everything");
    press("nothing");
    const elsewhere = other.choose(before, "nothing");
    press("everything");
    await pass(2000);
    expect(await elsewhere).toBe(true);
    expect(screen.getByRole("alert").textContent).toBe(BACK);
    endsOn(server, "nothing");
  });

  it("two tabs, one after the other: the newest pick of the last tab holds in both", async () => {
    const server = aServer("who");
    server.next = Array.from({ length: 6 }, () => trip(50, 50));
    const other = services(server);
    await open(server);
    ENE.forEach(press);
    await pass(2000);
    endsOn(server, "everything");
    const tab = showsSending(other.client);
    const picks = NEN.map((shows) => tab.choose(server.now, shows));
    await pass(2000);
    expect(await Promise.all(picks)).toEqual([false, false, true]);
    expect(server.now.shows).toBe("nothing");
  });

  it("No names that can't be saved goes out again by itself, less and less often, until the page ends", async () => {
    const server = aServer("who");
    server.next = Array.from({ length: 12 }, () => lost);
    const { client } = await open(server);
    const stop = sendKeptShows(client);
    press("nothing");
    const at: number[] = [];
    const began = Date.now();
    for (let sent = 1; Date.now() - began < 920_000; sent = server.sent.length) {
      await pass(1000);
      if (server.sent.length > sent) at.push((Date.now() - began) / 1000);
    }
    expect(at.map((t, i) => t - (at[i - 1] ?? 0))).toEqual([5, 10, 20, 40, 80, 160, 300, 300]);
    server.next = [];
    await pass(300_000);
    endsOn(server, "nothing");
    const { length } = server.sent;
    await pass(3_600_000);
    expect(server.sent).toHaveLength(length);
    server.next = [lost];
    press("everything");
    await pass(10);
    server.next = [lost];
    press("nothing");
    await pass(10);
    stop();
    const ended = server.sent.length;
    await pass(3_600_000);
    expect(server.sent).toHaveLength(ended);
  });
});
