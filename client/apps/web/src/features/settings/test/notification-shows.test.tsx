import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { NotificationSettings, NotificationSettingsChange } from "@cadenza/app-transport/api";
import { sendKeptShows, showsSending } from "../../../app/notificationShows.ts";
import { fullStorage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const KEPT = "cadenza.notify-shows";
const MARK = "cadenza-shows-less";
const ORDER = ["nothing", "who", "everything"];

/** A server with numbered choices, as the real one takes and refuses them. */
function aServer(shows: string) {
  const at = {
    now: {
      question: true,
      review: true,
      request: true,
      publish: true,
      shows,
      shows_rev: 5,
      private_titles: shows !== "everything",
      quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
    } as NotificationSettings,
    sent: [] as (NotificationSettingsChange & { keepalive?: boolean })[],
    /** What becomes of the next requests, in turn; without one a request is simply taken. */
    next: [] as ((take: () => object) => object | Promise<object>)[],
    take(c: NotificationSettingsChange): { status?: number; body: unknown } {
      const more = ORDER.indexOf(c.shows ?? "") > ORDER.indexOf(at.now.shows ?? "");
      if (more && c.shows_rev !== undefined && c.shows_rev !== at.now.shows_rev)
        return { status: 409, body: { error: { kind: "conflict", message: "changed", reason: "stale", notifications: at.now } } };
      at.now = { ...at.now, shows: c.shows, private_titles: c.shows !== "everything", shows_rev: (at.now.shows_rev ?? 0) + 1 };
      return { body: at.now };
    },
  };
  return at;
}
type Server = ReturnType<typeof aServer>;

function services(server: Server) {
  return makeServices(
    settingsRoutes({
      "GET /api/v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }),
      "GET /api/v1/notifications/settings": () => ({ body: server.now }),
      "POST /api/v1/notifications/settings/change": (req) => {
        const c = req.body as NotificationSettingsChange;
        server.sent.push(c);
        const take = () => server.take(c);
        return (server.next.shift() ?? ((f) => f()))(take) as { body: unknown };
      },
    }),
  ).services;
}

const radio = (name: string) => screen.getByRole<HTMLInputElement>("radio", { name: new RegExp(`^${name}`) });
async function open(server: Server, own = services(server)) {
  const page = renderWith(<SettingsPage params={{ "*": "notifications" }} />, own);
  await waitFor(() => expect(radio("Everything").disabled).toBe(false));
  return { ...page, services: own };
}
const noAnswer = () => Promise.reject(new TypeError("Failed to fetch"));
/** Holds a request back before the server has it; let it go with release. */
function held() {
  const { promise, resolve } = Promise.withResolvers<void>();
  return { late: (take: () => object) => promise.then(take), release: resolve };
}

let marks: Set<string>;
beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("cadenza.account", "o_1");
  marks = new Set();
  vi.stubGlobal("caches", {
    open: vi.fn(async (k: string) => void marks.add(k)),
    delete: vi.fn(async (k: string) => marks.delete(k)),
    has: vi.fn(async (k: string) => marks.has(k)),
  });
});
afterEach(() => vi.unstubAllGlobals());

describe("Settings → Notifications: a choice of what shows, on a server that numbers them", () => {
  it("goes out as it is picked, with its number, without reading anything first, and outlasts the page", async () => {
    const server = aServer("who");
    const own = services(server);
    const call = vi.spyOn(own.client, "call");
    await open(server, own);
    call.mockClear();
    fireEvent.click(radio("Everything"));
    expect(call.mock.calls).toEqual([
      ["notification-settings-change", { body: { shows: "everything", shows_rev: 5 }, keepalive: true, noWait: true }],
    ]);
    expect(radio("Everything").checked).toBe(true);
    expect(await screen.findByText("Notifications show everything")).toBeTruthy();
    expect(localStorage.getItem(KEPT)).toBeNull();
  });

  it("does not send Everything again after a 429, even on leaving or restarting, but retries No names", async () => {
    const server = aServer("who");
    const sending = showsSending(services(server).client);
    const wait = () => ({ status: 429, body: { error: { kind: "rate_limited", message: "wait", reason: "wait", retry_after: 1 } } });
    vi.useFakeTimers();
    try {
      server.next = [wait];
      const more = sending.choose(server.now, "everything");
      await vi.advanceTimersByTimeAsync(2000);
      expect(server.sent).toEqual([{ shows: "everything", shows_rev: 5 }]);
      expect(await more).toBe(false);
      window.dispatchEvent(new Event("pagehide"));
      await showsSending(services(server).client).resend();
      expect(localStorage.getItem("cadenza.notify-more")).toBeNull();
      expect(localStorage.getItem(KEPT)).toBeNull();
      server.next = [wait];
      const less = sending.choose(server.now, "nothing");
      await vi.advanceTimersByTimeAsync(2000);
      expect(await less).toBe(true);
      expect(server.sent.map((c) => c.shows)).toEqual(["everything", "nothing", "nothing"]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("hands an unanswered Everything to the browser again when leaving, on its original number", async () => {
    const server = aServer("who");
    const first = held();
    server.next = [first.late];
    const page = await open(server);
    const call = vi.spyOn(page.services.client, "call");
    fireEvent.click(radio("Everything"));
    await act(async () => {
      window.dispatchEvent(new Event("pagehide"));
      window.dispatchEvent(new Event("pagehide"));
    });
    expect(server.now.shows).toBe("everything");
    expect(server.sent[1]).toEqual({ shows: "everything", shows_rev: 5 });
    const requests = call.mock.calls.filter(([name]) => name === "notification-settings-change");
    await act(async () => first.release());
    expect(requests).toEqual([requests[0], requests[0]]);
    expect(requests[0]?.[1]).toMatchObject({ keepalive: true });
  });

  it("does not undo Everything when leaving interrupts the first request before the handoff answers", async () => {
    const server = aServer("who");
    const first = Promise.withResolvers<object>();
    const reply = held();
    server.next = [
      () => first.promise,
      (take) => {
        const answer = take();
        return reply.late(() => answer);
      },
    ];
    const sending = showsSending(services(server).client);
    const choice = sending.choose(server.now, "everything");
    window.dispatchEvent(new Event("pagehide"));
    await waitFor(() => expect(server.now.shows).toBe("everything"));
    first.reject(new TypeError("Failed to fetch"));
    await choice;
    reply.release();
    const change = { shows: "everything", shows_rev: 5 };
    expect(server.sent).toEqual([change, change]);
    expect(server.now.shows).toBe("everything");
  });

  it("hands off once when the first request fails a task before pagehide", async () => {
    const server = aServer("who");
    server.next = [noAnswer];
    const sending = showsSending(services(server).client);
    vi.useFakeTimers();
    try {
      const choice = sending.choose(server.now, "everything");
      await vi.advanceTimersByTimeAsync(20);
      const change = { shows: "everything", shows_rev: 5 };
      expect.soft(server.sent).toEqual([change]);
      window.dispatchEvent(new Event("pagehide"));
      window.dispatchEvent(new Event("pagehide"));
      await vi.runAllTimersAsync();
      await choice;
      await showsSending(services(server).client).resend();
      expect(server.sent).toEqual([change, change]);
      expect(localStorage.getItem(KEPT)).toBeNull();
      expect(localStorage.getItem("cadenza.notify-more")).toBeNull();
      expect(sending.getState().unsaved).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([500, 503])("a late %i after handoff cannot undo another tab's confirmation", async (status) => {
    const server = aServer("who");
    const first = Promise.withResolvers<object>();
    const duplicate = held();
    server.next = [() => first.promise, duplicate.late];
    const a = showsSending(services(server).client);
    const choice = a.choose(server.now, "everything");
    window.dispatchEvent(new Event("pagehide"));
    await waitFor(() => expect(server.sent).toHaveLength(2));
    const b = showsSending(services(server).client);
    expect(await b.choose(server.now, "everything")).toBe(true);
    window.dispatchEvent(new Event("pageshow"));
    first.resolve({ status, body: { error: { kind: "internal", message: "failed" } } });
    await choice;
    duplicate.release();
    await act(async () => {});
    expect(server.now.shows).toBe("everything");
    expect(server.sent).toHaveLength(3);
  });

  it("ignores a handoff conflict from a forgotten account", async () => {
    const server = aServer("who");
    const duplicate = held();
    server.next = [noAnswer, duplicate.late];
    const sending = showsSending(services(server).client);
    const choice = sending.choose(server.now, "everything");
    window.dispatchEvent(new Event("pagehide"));
    await choice;
    sending.forget();
    localStorage.setItem("cadenza.account", "o_2");
    server.take({ shows: "nothing" });
    duplicate.release();
    await act(async () => {});
    expect(server.sent).toHaveLength(2);
    expect(sending.newest(aServer("who").now).shows).toBe("who");
  });

  it.each(["first", "last"])("a successful handoff answering %s leaves no error", async (order) => {
    const server = aServer("who");
    const first = Promise.withResolvers<object>();
    const duplicate = held();
    server.next = [() => first.promise, duplicate.late];
    const sending = showsSending(services(server).client);
    const choice = sending.choose(server.now, "everything");
    window.dispatchEvent(new Event("pagehide"));
    if (order === "first") await act(async () => duplicate.release());
    first.reject(new TypeError("Failed to fetch"));
    await choice;
    if (order === "last") await act(async () => duplicate.release());
    expect(sending.getState().said?.shows).toBe("everything");
    expect(sending.getState().unsaved).toBeUndefined();
  });

  it.each(["choice", "account", "timeout"] as const)("stops waiting for pagehide on a new %s", async (end) => {
    const server = aServer("who");
    server.next = [noAnswer];
    const sending = showsSending(services(server).client);
    vi.useFakeTimers();
    try {
      const choice = sending.choose(server.now, "everything");
      await vi.advanceTimersByTimeAsync(999);
      expect.soft(server.sent).toHaveLength(1);
      if (end === "choice") await sending.choose(server.now, "nothing");
      if (end === "account") sending.forget();
      if (end === "timeout") await vi.advanceTimersByTimeAsync(1);
      await vi.advanceTimersByTimeAsync(0);
      expect(sending.getState().busy).toBeFalsy();
      window.dispatchEvent(new Event("pagehide"));
      await vi.runAllTimersAsync();
      expect(await choice).toBe(false);
      const expected = { choice: ["nothing"], account: [], timeout: ["who"] };
      expect(server.sent.map((c) => c.shows)).toEqual(["everything", ...expected[end]]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("steps past its own first increase when the next click is already waiting", async () => {
    const server = aServer("nothing");
    const sending = showsSending(services(server).client);
    const first = sending.choose(server.now, "who");
    const next = sending.choose(server.now, "everything");
    expect(await first).toBe(false);
    expect(await next).toBe(true);
    expect(server.sent.map((c) => c.shows_rev)).toEqual([5, 6]);
  });

  it("still takes back a server failure while the page stays open", async () => {
    const server = aServer("who");
    server.next = [() => ({ status: 500, body: {} })];
    const sending = showsSending(services(server).client);
    expect(await sending.choose(server.now, "everything")).toBe(false);
    window.dispatchEvent(new Event("pagehide"));
    expect(server.sent.map((c) => c.shows)).toEqual(["everything", "who"]);
    expect(sending.getState().unsaved).toBe("more");
  });

  it("never stores an unanswered Everything or sends it on restart", async () => {
    const server = aServer("who");
    const first = held();
    server.next = [first.late];
    const page = await open(server);
    fireEvent.click(radio("Everything"));
    expect.soft(localStorage.getItem("cadenza.notify-more")).toBeNull();
    page.unmount();
    const next = services(server);
    await showsSending(next.client).resend();
    await open(server, next);
    expect.soft(radio("Who and where").checked).toBe(true);
    server.take({ shows: "nothing" });
    await act(async () => first.release());
    expect(server.sent).toHaveLength(1);
    expect(server.now.shows).toBe("nothing");
  });

  it("discards an older browser's pending Everything on restart", async () => {
    const server = aServer("who");
    localStorage.setItem("cadenza.notify-more", JSON.stringify({ account: "o_1", shows: "everything", rev: 5 }));
    const next = services(server);
    await showsSending(next.client).resend();
    expect(server.sent).toHaveLength(0);
    expect(localStorage.getItem("cadenza.notify-more")).toBeNull();
    await open(server, next);
    expect(radio("Who and where").checked).toBe(true);
  });

  it("keeps the number on screen when Who and where is refused after a newer No names", async () => {
    const server = aServer("everything");
    const first = held();
    server.next = [first.late];
    await open(server);
    fireEvent.click(radio("Who and where"));
    await waitFor(() => expect(server.sent).toHaveLength(1));
    server.take({ shows: "nothing" });
    expect(radio("Who and where").checked).toBe(true);
    fireEvent.click(radio("Everything"));
    await act(async () => first.release());
    expect(server.sent.map((s) => s.shows_rev)).toEqual([5, 5]);
    expect(server.now.shows).toBe("nothing");
    expect(radio("No names").checked).toBe(true);
  });

  it("steps past No names when the new click itself gets that choice confirmed", async () => {
    const server = aServer("everything");
    server.next = [noAnswer];
    await open(server);
    fireEvent.click(radio("No names"));
    await screen.findByText(/^Not saved on the server yet/);
    fireEvent.click(radio("Everything"));
    await waitFor(() => expect(server.sent).toHaveLength(3));
    expect(server.sent.map((s) => s.shows_rev)).toEqual([5, 5, 6]);
    expect(server.now.shows).toBe("everything");
  });

  for (const [start, less, label] of [
    ["everything", "who", "Who and where"],
    ["who", "nothing", "No names"],
  ] as const) {
    it(`never keeps ${start} as a rollback after another device chose No names`, async () => {
      const server = aServer(start);
      const first = held();
      server.next = [first.late, noAnswer, noAnswer];
      await open(server);
      fireEvent.click(radio(label));
      await waitFor(() => expect(server.sent).toHaveLength(1));
      server.take({ shows: "nothing" });
      fireEvent.click(radio("Everything"));
      await act(async () => first.release());
      expect.soft(server.sent.map((s) => s.shows)).toEqual([less, "everything"]);
      expect.soft(localStorage.getItem(KEPT)).toBeNull();
      expect(radio("No names").checked).toBe(true);
    });
  }

  it("a late Everything loses to No names, also where No names was there before", async () => {
    for (const start of ["who", "nothing"]) {
      const server = aServer(start);
      const first = held();
      server.next = [first.late];
      const page = await open(server);
      fireEvent.click(radio("Everything"));
      expect(radio("Everything").checked).toBe(true);
      fireEvent.click(radio("No names"));
      expect(radio("No names").checked).toBe(true);
      expect(await screen.findByText("Notifications show no names")).toBeTruthy();
      first.release();
      await waitFor(() => expect(radio("No names").closest("fieldset")?.getAttribute("aria-busy")).toBe("false"));
      expect(server.now.shows).toBe("nothing");
      expect(radio("No names").checked).toBe(true);
      expect(screen.queryByText("Not saved. Try again.")).toBeNull();
      page.unmount();
    }
  });

  it("a choice made on settings another device changed since is refused, shows theirs, and isn't sent again", async () => {
    const server = aServer("who");
    const page = await open(server);
    server.take({ shows: "nothing" });
    fireEvent.click(radio("Everything"));
    expect(await screen.findByText("Not saved. Try again.")).toBeTruthy();
    expect(radio("No names").checked).toBe(true);
    await showsSending(page.services.client).resend();
    expect(server.sent).toHaveLength(1);
    // Picked again, it was made on what the other device chose.
    fireEvent.click(radio("Everything"));
    await waitFor(() => expect(server.now.shows).toBe("everything"));
    expect(screen.queryByText("Not saved. Try again.")).toBeNull();
  });

  it("showing more without an answer is taken back, whether the server has it, gets it later or never", async () => {
    for (const arrives of ["before", "after", "never"]) {
      const server = aServer("who");
      let late = () => {};
      server.next = [
        (take) => {
          if (arrives === "before") take();
          if (arrives === "after") late = () => void take();
          return noAnswer();
        },
      ];
      const page = await open(server);
      fireEvent.click(radio("Everything"));
      expect(await screen.findByText("Not saved. Try again.")).toBeTruthy();
      await waitFor(() => expect(localStorage.getItem(KEPT)).toBeNull());
      late();
      expect(server.now.shows, arrives).toBe("who");
      expect(radio("Who and where").checked).toBe(true);
      expect(server.sent.map((s) => s.shows)).toEqual(["everything", "who"]);
      page.unmount();
    }
  });

  it("showing less is kept and held to until an answer confirms it, also after the app was closed", async () => {
    const server = aServer("everything");
    server.next = [noAnswer, noAnswer];
    const page = await open(server);
    fireEvent.click(radio("No names"));
    expect(await screen.findByText(/^Not saved on the server yet/)).toBeTruthy();
    expect(radio("No names").checked).toBe(true);
    expect(marks.has(MARK)).toBe(true);
    page.unmount();
    marks.clear(); // a sign-out dropped the caches
    const again = await open(server);
    expect(radio("No names").checked).toBe(true);
    const stop = sendKeptShows(again.services.client); // still no answer
    await waitFor(() => expect(marks.has(MARK)).toBe(true));
    await waitFor(() => expect(server.sent).toHaveLength(2));
    await waitFor(() => expect(radio("No names").closest("fieldset")?.getAttribute("aria-busy")).toBe("false"));
    window.dispatchEvent(new Event("online"));
    await waitFor(() => expect(server.now.shows).toBe("nothing"));
    await waitFor(() => expect(marks.has(MARK)).toBe(false));
    expect(localStorage.getItem(KEPT)).toBeNull();
    expect(screen.queryByText(/^Not saved/)).toBeNull();
    window.dispatchEvent(new Event("focus"));
    expect(server.sent).toHaveLength(3);
    stop();
  });

  it("a kept choice never raises what another device chose meanwhile", async () => {
    const server = aServer("everything");
    server.next = [noAnswer];
    const page = await open(server);
    fireEvent.click(radio("Who and where"));
    await screen.findByText(/^Not saved on the server yet/);
    server.take({ shows: "nothing" });
    await showsSending(page.services.client).resend();
    expect(server.now.shows).toBe("nothing");
    await waitFor(() => expect(radio("No names").checked).toBe(true));
    expect(localStorage.getItem(KEPT)).toBeNull();
  });

  it("one at a time: showing more waits for what is on its way, and the page shows less until then", async () => {
    const server = aServer("everything");
    const first = held();
    server.next = [first.late];
    await open(server);
    fireEvent.click(radio("No names"));
    fireEvent.click(radio("Who and where"));
    expect(radio("No names").checked).toBe(true);
    await waitFor(() => expect(server.sent.map((c) => c.shows)).toEqual(["nothing"]));
    first.release();
    await waitFor(() => expect(server.now.shows).toBe("who"));
    expect(server.sent[1]).toEqual({ shows: "who", shows_rev: 6 });
    await waitFor(() => expect(radio("Who and where").checked).toBe(true));
  });

  it("another account in this browser gets nothing of it", async () => {
    const server = aServer("everything");
    server.next = [noAnswer];
    const page = await open(server);
    fireEvent.click(radio("No names"));
    await screen.findByText(/^Not saved on the server yet/);
    page.unmount();
    localStorage.setItem("cadenza.account", "o_2");
    const other = aServer("everything");
    const own = services(other);
    sendKeptShows(own.client)();
    await waitFor(() => expect(marks.has(MARK)).toBe(false));
    await open(other, own);
    expect(radio("Everything").checked).toBe(true);
    expect(other.sent).toEqual([]);
    showsSending(own.client).forget();
    expect(localStorage.getItem(KEPT)).toBeNull();
  });

  it("a browser without room still holds to less in this page, and makes room for the mark", async () => {
    const server = aServer("everything");
    server.next = [noAnswer];
    const page = await open(server);
    const room = fullStorage();
    marks.add("cadenza-shell-v2");
    vi.mocked(caches.open).mockImplementation(async (k) => {
      if (marks.has("cadenza-shell-v2")) throw new DOMException("full", "QuotaExceededError");
      marks.add(k);
      return undefined as unknown as Cache;
    });
    fireEvent.click(radio("No names"));
    await screen.findByText(/^Not saved on the server yet/);
    expect(radio("No names").checked).toBe(true);
    await waitFor(() => expect(marks.has(MARK)).toBe(true));
    await showsSending(page.services.client).resend();
    expect(server.now.shows).toBe("nothing");
    room();
  });
});
