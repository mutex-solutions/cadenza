import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { updateCheckHint } from "@cadenza/app-state/web";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { UpdateCheckSection } from "./UpdateCheckSection.tsx";

const PATH = "/api/v1/admin/update-check";
const PAGE = "https://github.com/mutex-solutions/cadenza/releases/tag/v0.4.1";

describe("UpdateCheckSection", () => {
  afterEach(() => vi.useRealTimers());

  it("names a newer version, shows the request, and turns the check off", async () => {
    const { services, f } = makeServices({
      [`GET ${PATH}`]: () => ({
        body: {
          state: "on",
          request: ["GET https://updates.example", "X-Client-Version: 0.4.0"],
          last_at: Date.now(),
          last_result: "ok",
          new_version: "0.4.1",
          new_version_url: PAGE,
        },
      }),
      [`POST ${PATH}`]: () => ({ body: { state: "off" } }),
    });
    renderWith(<UpdateCheckSection />, services);
    // In the words of the library's menu.
    const news = updateCheckHint({ state: "on", new_version: "0.4.1" }, true) ?? "";
    expect((await screen.findByRole("link", { name: new RegExp(news) })).getAttribute("href")).toBe(PAGE);
    expect(screen.getByText("Last try: now · answered")).toBeTruthy();
    expect(screen.getByText("Show an example with this server's id")).toBeTruthy();
    expect(screen.getByText(/X-Client-Version: 0\.4\.0/)).toBeTruthy();
    fireEvent.click(screen.getByRole("switch", { name: "Ask for the newest version once a day" }));
    expect(await screen.findByText("Nothing has been sent.")).toBeTruthy();
    expect(f.of("POST", PATH)[0]?.body).toEqual({ on: false });
    expect(screen.queryByText(/is out/)).toBeNull();
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false");
  });

  it("keeps up with the server while it stays open", async () => {
    vi.useFakeTimers({ now: new Date(2027, 0, 5, 9, 5) });
    let state: object = { state: "on", first_at: Date.now() + 3600_000 };
    const { services, f } = makeServices({ [`GET ${PATH}`]: () => ({ body: state }) });
    renderWith(<UpdateCheckSection />, services);
    const later = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
    await later(0);
    expect(screen.getByText(/^Begins on 5 Jan 2027, 10:05 at the earliest.* Nothing has been sent yet\.$/)).toBeTruthy();
    state = { state: "on", last_at: Date.now() + 3600_000 };
    await later(3600_000);
    expect(screen.getByText("Last try: now · waiting for the answer")).toBeTruthy();
    expect(screen.queryByText(/Nothing has been sent/)).toBeNull();
    state = { ...state, last_result: "ok" };
    await later(5000);
    expect(screen.getByText("Last try: now · answered")).toBeTruthy();
    const reads = f.of("GET", PATH).length;
    await later(3600_000);
    expect(f.of("GET", PATH)).toHaveLength(reads); // nothing to wait for
    state = { ...state, new_version: "0.4.1", new_version_url: PAGE };
    window.dispatchEvent(new Event("focus"));
    await later(0);
    expect(screen.getByRole("link", { name: /Version 0\.4\.1 is out/ })).toBeTruthy();
    state = { state: "off" };
    document.dispatchEvent(new Event("visibilitychange"));
    await later(0);
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false");
  });

  it("shows what the server has after a switch that failed", async () => {
    let state = "off";
    const { services } = makeServices({
      [`GET ${PATH}`]: () =>
        state === "gone" ? { status: 500, body: { error: { kind: "internal", message: "down" } } } : { body: { state } },
      [`POST ${PATH}`]: () => {
        state = state === "off" ? "on" : "gone"; // stored, but the answer was lost
        return { status: 500, body: { error: { kind: "internal", message: "no answer" } } };
      },
    });
    renderWith(<UpdateCheckSection />, services);
    const check = await screen.findByRole("switch");
    expect(check.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(check);
    await vi.waitFor(() => expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("true"));
    expect(screen.getByText("No answer.")).toBeTruthy();
    // When the server doesn't say either, nothing is claimed.
    fireEvent.click(screen.getByRole("switch"));
    await vi.waitFor(() => expect(screen.queryByRole("switch")).toBeNull());
    expect(screen.getByRole("heading", { name: "Updates" })).toBeTruthy(); // it says what the error is about
  });

  it("shows no switch after one that failed until a read succeeds", async () => {
    const down = { status: 500, body: { error: { kind: "internal", message: "down" } } };
    const waiting: ((answer: object) => void)[] = [];
    let reads = 0;
    const { services } = makeServices({
      [`GET ${PATH}`]: () =>
        reads++ === 0
          ? { body: { state: "off" } }
          : new Promise<{ status?: number; body: object }>((done) => waiting.push((a) => done(a as { body: object }))),
      [`POST ${PATH}`]: () => down, // stored, but the answer was lost
    });
    renderWith(<UpdateCheckSection />, services);
    const answer = (i: number, a: object) =>
      act(async () => {
        waiting[i]?.(a);
        await new Promise((done) => setTimeout(done, 0));
      });
    fireEvent.click(await screen.findByRole("switch"));
    await vi.waitFor(() => expect(waiting).toHaveLength(1));
    expect(screen.queryByRole("switch")).toBeNull();
    window.dispatchEvent(new Event("focus")); // a second read, inside the first
    await vi.waitFor(() => expect(waiting).toHaveLength(2));
    await answer(0, down);
    await answer(1, down);
    expect(screen.queryByRole("switch")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /try again|retry/i }));
    await vi.waitFor(() => expect(waiting).toHaveLength(3));
    await answer(2, { body: { state: "on" } });
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("true");
  });

  it("drops an older read that comes after a switch", async () => {
    let release = () => undefined as void;
    let reads = 0;
    const { services } = makeServices({
      [`GET ${PATH}`]: async () => {
        if (reads++ > 0) await new Promise<void>((done) => (release = done));
        return { body: { state: "on" } };
      },
      [`POST ${PATH}`]: () => ({ body: { state: "off" } }),
    });
    renderWith(<UpdateCheckSection />, services);
    const check = await screen.findByRole("switch");
    window.dispatchEvent(new Event("focus"));
    await vi.waitFor(() => expect(reads).toBe(2));
    fireEvent.click(check);
    await vi.waitFor(() => expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false"));
    await act(async () => {
      release();
      await new Promise((done) => setTimeout(done, 0));
    });
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false");
  });

  it.each([
    ["Yes", true, "on"],
    ["No thanks", false, "off"],
  ])("asks a server's admin once where it is off by default: %s", async (answer, on, state) => {
    const { services, f } = makeServices({
      [`GET ${PATH}`]: () => ({ body: { state: "ask" } }),
      [`POST ${PATH}`]: () => ({ body: { state } }),
    });
    renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText("Check for new versions?")).toBeTruthy();
    expect(screen.getByText(/^Once a day this server asks .* random id, its own version, how it was installed and its mode/)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: answer }));
    expect((await screen.findByRole("switch")).getAttribute("aria-checked")).toBe(String(on));
    expect(f.of("POST", PATH)[0]?.body).toEqual({ on });
    expect(screen.queryByText("Check for new versions?")).toBeNull();
  });

  it.each([
    ["env_off", /CADENZA_UPDATE_CHECK or DO_NOT_TRACK/],
    ["log", /CADENZA_UPDATE_CHECK=log/],
    ["no_key", /This build never asks/],
  ])("has no switch in the state %s and says why", async (state, why) => {
    const { services } = makeServices({ [`GET ${PATH}`]: () => ({ body: { state } }) });
    renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
