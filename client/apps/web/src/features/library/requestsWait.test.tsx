import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { libItem, libPage, makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { shared } from "../sharing/fixtures.ts";
import LibraryPage from "./LibraryPage.tsx";

const waits = () => document.querySelector(".lib-main > .lib-wait");
const request = /Mai wants to share an artifact/;
const down = { status: 500, body: { error: { kind: "internal", message: "shared down" } } };
type Reply = Awaited<ReturnType<Routes[string]>>;

/** A library whose share requests are answered when the test says so. */
async function open() {
  const asked: ((reply: Reply) => void)[] = [];
  const { services } = makeServices({
    "GET /api/v1/library": () => libPage([libItem("t1")]),
    "GET /api/v1/shared": () => new Promise<Reply>((done) => asked.push(done)),
  });
  const listeners = new Set<() => void>();
  services.onChange = (f) => {
    listeners.add(f);
    return () => listeners.delete(f);
  };
  const show = () => renderWith(<LibraryPage />, services);
  show();
  await vi.waitFor(() => screen.getByRole("link", { name: /^Artifact t1/ }));
  await vi.waitFor(() => expect(asked).toHaveLength(1));
  const answer = (n: number, reply: Reply) => act(async () => asked[n]?.(reply));
  return { asked, answer, show, services, resync: () => act(() => listeners.forEach((f) => f())) };
}

beforeEach(() => history.replaceState(null, "", "/"));
afterEach(() => vi.useRealTimers());

describe("the rows wait for the share requests above them", () => {
  it.each([
    ["a request came", { body: { items: [shared()] } }, request],
    ["they can't be loaded", down, "Shared down."],
  ])("until %s", async (_, reply, text) => {
    const t = await open();
    expect(waits()?.textContent).toBe("Loading…");
    await t.answer(0, reply);
    expect(await screen.findByText(text)).toBeTruthy();
    expect(waits()).toBeNull();
  });

  it("until none waits", async () => {
    const t = await open();
    expect(waits()).toBeTruthy();
    await t.answer(0, { body: { items: [] } });
    await waitFor(() => expect(waits()).toBeNull());
    expect(screen.queryByRole("heading", { name: "Share requests" })).toBeNull();
  });

  it("until the answer that counts, when they were asked for again meanwhile", async () => {
    const t = await open();
    t.resync();
    await waitFor(() => expect(t.asked).toHaveLength(2));
    await t.answer(0, { body: { items: [shared()] } });
    expect(screen.queryByText(request)).toBeNull();
    expect(waits()).toBeTruthy();
    await t.answer(1, { body: { items: [shared()] } });
    expect(await screen.findByText(request)).toBeTruthy();
    expect(waits()).toBeNull();
  });

  it("for 3 seconds at most, and never again without an answer", async () => {
    vi.useFakeTimers();
    const end = Date.now() + 3_000;
    const t = await open();
    await act(() => vi.advanceTimersByTimeAsync(end - Date.now() - 1));
    expect(waits()).toBeTruthy();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(waits()).toBeNull();
    cleanup();
    t.show();
    expect(waits()).toBeNull();
  });

  it("but one that is answered after those seconds shows too", async () => {
    await import("../sharing/ShareRequests.tsx");
    vi.useFakeTimers();
    const t = await open();
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(waits()).toBeNull();
    for (const n of t.asked.keys()) await t.answer(n, { body: { items: [shared()] } });
    expect(screen.getByText(request)).toBeTruthy();
  });

  it("but one that came as their part was drawn, before it listened, shows too", async () => {
    await import("../sharing/ShareRequests.tsx");
    const t = await open();
    // The library stops listening once the part is there: the news comes just before that.
    const { onChange } = t.services;
    let late = true;
    t.services.onChange = (f) => {
      const stop = onChange(f);
      return () => {
        if (late) f();
        late = false;
        stop();
      };
    };
    t.resync();
    await waitFor(() => expect(t.asked).toHaveLength(2));
    await t.answer(1, { body: { items: [] } });
    await waitFor(() => expect(t.asked).toHaveLength(3));
    await t.answer(2, { body: { items: [shared()] } });
    expect(await screen.findByText(request)).toBeTruthy();
  });
});

describe("coming back to the library", () => {
  it("shows the requests known before at once, and keeps them when they can't be read again", async () => {
    const t = await open();
    await t.answer(0, { body: { items: [shared()] } });
    expect(await screen.findByText(request)).toBeTruthy();
    cleanup();
    t.show();
    expect(screen.getByText(request)).toBeTruthy();
    expect(waits()).toBeNull();
    await waitFor(() => expect(t.asked).toHaveLength(2));
    await t.answer(1, down);
    expect(screen.getByText(request)).toBeTruthy();
    expect(screen.queryByText("Shared down.")).toBeNull();
  });

  it("takes away a request answered elsewhere", async () => {
    const t = await open();
    await t.answer(0, { body: { items: [shared()] } });
    cleanup();
    t.show();
    await waitFor(() => expect(t.asked).toHaveLength(2));
    await t.answer(1, { body: { items: [] } });
    await waitFor(() => expect(screen.queryByText(request)).toBeNull());
  });
});
