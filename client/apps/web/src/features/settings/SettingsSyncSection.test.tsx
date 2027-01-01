import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { showsSending } from "../../app/notificationShows.ts";
import { applyTextSize, textSizePref } from "../../app/prefs.ts";
import { everythingSeenPref, notesStartPref } from "../../app/notePrefs.ts";
import { join, setSyncChoice, startSettingsSync, syncThrough } from "../../app/settingsSync.ts";
import { enterSource } from "../../app/unsentStore.ts";
import { HOSTED_URL, SYNC_OFF, sourceId } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { currentLook, setLook } from "../../theme/look.ts";
import controls from "@cadenza/ui-web/ui.css?inline";
import styles from "./settings.css?inline";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

afterEach(() => {
  setSyncChoice(SYNC_OFF);
  setLook({ appearance: "auto" });
  localStorage.clear();
  sessionStorage.clear();
  textSizePref.set("m");
  applyTextSize("m");
  notesStartPref.set("level");
  everythingSeenPref.set(false);
});

/** The phone's sentences: the web says the same. */
const PHONE = S.phoneSettings;

const DEFAULT_NOTIFICATION_SETTINGS = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

type Doc = Record<string, { v: unknown; t: number; by?: string }>;

type Docs = { appearance?: Doc; notifications?: Doc; notes?: Doc };

/** A server with nothing synced yet, unless held says otherwise; merges answer with merged. */
function server(held: Docs = {}, merged: Docs = {}, features: string[] = ["notes"]) {
  let prefs = { ...DEFAULT_NOTIFICATION_SETTINGS };
  return makeServices({
    "GET /api/v1/settings-sync/appearance": () => ({ body: { settings: held.appearance ?? {} } }),
    "GET /api/v1/settings-sync/notifications": () => ({ body: { settings: held.notifications ?? {} } }),
    "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: merged.appearance ?? {} } }),
    "POST /api/v1/settings-sync/notifications": () => ({ body: { settings: merged.notifications ?? {} } }),
    "GET /api/v1/version": () => ({ body: { server: "0.3.5", features } }),
    "GET /api/v1/settings-sync/notes": () => ({ body: { settings: held.notes ?? {} } }),
    "POST /api/v1/settings-sync/notes": () => ({ body: { settings: merged.notes ?? {} } }),
    "GET /api/v1/notifications/settings": () => ({ body: prefs }),
    "POST /api/v1/notifications/settings": (r) => {
      prefs = r.body as typeof prefs;
      return { body: prefs };
    },
    "DELETE /api/v1/settings-sync": () => ({ body: {} }),
    // another source's sign-in, renewed
    "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
  });
}

const turnOn = () => fireEvent.click(screen.getByRole("switch", { name: "Sync this browser's settings" }));

describe("SettingsSyncSection", () => {
  it.each([
    [390, 16],
    [390, 32],
    [1100, 16],
  ] as const)("gives both sync actions a full row only on a phone (%i, %ipx text)", (width, size) => {
    const sheet = document.createElement("style");
    sheet.textContent = `html { font-size: ${size}px }` + controls + styles;
    const viewport = (window as unknown as { happyDOM: { setViewport(size: { width: number }): void } }).happyDOM;
    const before = window.innerWidth;
    viewport.setViewport({ width });
    document.head.append(sheet);
    try {
      expect(window.matchMedia("(max-width: 40rem)").matches).toBe(width === 390);
      setSyncChoice({ ...SYNC_OFF, on: true, joined: true });
      const { services } = server();
      services.sources.setEnabled(true, "local");
      renderWith(<SettingsSyncSection say={() => {}} />, services);
      for (const name of [/Sync through/, /Stop here/]) {
        const button = screen.getByRole("button", { name });
        expect(getComputedStyle(button).flexBasis).toBe(width === 390 ? "100%" : "8rem");
      }
    } finally {
      viewport.setViewport({ width: before });
      sheet.remove();
    }
  });

  it("turns back off and explains when the server is away", async () => {
    const { services } = server();
    vi.spyOn(services.client, "call").mockRejectedValue(new Error("away"));
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    await act(async () => {
      turnOn();
    });
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("alert").textContent).toBeTruthy();
  });

  it("turns back off even if Appearance was clicked while starting", async () => {
    const { services } = server();
    const start = Promise.withResolvers<never>();
    vi.spyOn(services.client, "call").mockReturnValue(start.promise);
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    fireEvent.click(screen.getByRole("switch", { name: "Appearance" }));
    await act(async () => start.reject(new Error("away")));
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("alert").textContent).toBeTruthy();
  });

  it("is off until turned on, then sends this browser's appearance and notification choices", async () => {
    const { services, f } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    expect(sw.getAttribute("aria-checked")).toBe("false");
    turnOn();
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    const look = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { by: string }> };
    expect(Object.keys(look.settings).sort()).toEqual(["appearance", "font", "scheme", "style", "textSize"]);
    expect(look.settings.font?.by).toBe("browser");
    const notes = f.of("POST", "/api/v1/settings-sync/notifications")[0]?.body as { settings: Record<string, unknown> };
    expect(Object.keys(notes.settings).sort()).toEqual(["private_titles", "publish", "question", "quiet", "request", "review"]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says plainly where the settings are kept, and offers no choice of source when this server is the only one", () => {
    const { services } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    expect(document.body.textContent).toContain(`Off. When on, your settings are kept on ${location.host} and nowhere else.`);
    expect(document.body.textContent).toMatch(/Never synced: sign-ins, approvals and keys/);
    expect(screen.queryByLabelText("Sync through")).toBeNull();
    expect(screen.queryByRole("button", { name: "Sync through Cadenza Hosted" })).toBeNull();
  });

  it("applies a synced text size and a synced notification choice at once", async () => {
    const later = Date.now() + 60_000;
    const { services, f } = server(
      {},
      {
        appearance: { textSize: { v: "l", t: later } },
        notifications: { question: { v: !DEFAULT_NOTIFICATION_SETTINGS.question, t: later } },
      },
    );
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    await waitFor(() => expect(document.documentElement.dataset.textSize).toBe("l"));
    expect(textSizePref.get()).toBe("l");
    await waitFor(() => expect(f.of("POST", "/api/v1/notifications/settings")).toHaveLength(1));
    expect((f.of("POST", "/api/v1/notifications/settings")[0]?.body as { question: boolean }).question).toBe(
      !DEFAULT_NOTIFICATION_SETTINGS.question,
    );
  });

  it("applies only the parts of a synced look this app knows", async () => {
    const t = Date.now() + 60_000;
    const { services } = server(
      {},
      { appearance: { style: { v: "aurora", t }, scheme: { v: 7, t }, font: { v: "plex", t }, appearance: { v: "dim", t } } },
    );
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    await waitFor(() => expect(currentLook().font).toBe("plex"));
    expect(currentLook()).toEqual({ style: "terminal", scheme: "cadenza", font: "plex", appearance: "auto" });
    expect(document.documentElement.getAttribute("data-style")).not.toBe("aurora");
    setLook({ font: "geist" });
  });

  it.each([
    ["dark", "auto", "Use synced settings", "auto"],
    ["auto", "dark", "Use synced settings", "dark"],
    ["dark", "auto", "Use this browser's", "dark"],
    ["auto", "dark", "Use this browser's", "auto"],
  ] as const)("with %s here and %s synced at time zero, %s keeps %s", async (here, synced, button, expected) => {
    setLook({ appearance: here });
    textSizePref.set("l");
    const doc = { appearance: { appearance: { v: synced, t: 0 }, textSize: { v: "m", t: 0 } } };
    const { services, f } = server(doc, doc);
    const say = vi.fn();
    renderWith(<SettingsSyncSection say={say} />, services);
    turnOn();
    fireEvent.click(await screen.findByRole("button", { name: button }));
    await waitFor(() => expect(say).toHaveBeenCalled());
    expect(currentLook().appearance).toBe(expected);
    expect(textSizePref.get()).toBe(expected === here ? "l" : "m");
    const sent = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Doc };
    if (expected === here) expect(sent.settings.appearance?.t).toBeGreaterThan(0);
    else expect(sent.settings.appearance?.t).toBe(0);
  });

  it("the first time, asks whose settings to use when the server holds different ones; other devices' win by default", async () => {
    const say = vi.fn();
    const { services, f } = server({ appearance: { textSize: { v: "l", t: 5 } } }, { appearance: { textSize: { v: "l", t: 5 } } });
    renderWith(<SettingsSyncSection say={say} />, services);
    turnOn();
    const ask = await screen.findByRole("dialog", { name: "Which settings?" });
    expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Use synced settings" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const sent = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { t: number }> };
    expect(sent.settings.textSize?.t).toBe(0);
    await waitFor(() => expect(textSizePref.get()).toBe("l"));
    expect(say).toHaveBeenCalledWith("This browser now uses your synced settings");
  });

  it("asks the first time even when the synced settings match this browser's, and not again after the answer", async () => {
    const { services, f } = server({ appearance: { textSize: { v: "m", t: 5, by: "phone" } } });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    const ask = await screen.findByRole("dialog", { name: "Which settings?" });
    expect(ask.textContent).toContain("has settings from another device");
    expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Use synced settings" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    turnOn();
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
    turnOn();
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(2));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("can replace the synced settings with this browser's", async () => {
    const { services, f } = server({ appearance: { textSize: { v: "l", t: 5 } } });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Use this browser's" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const sent = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { v: unknown; t: number }> };
    expect(sent.settings.textSize).toMatchObject({ v: "m" });
    expect(sent.settings.textSize?.t).toBeGreaterThan(5);
  });

  it("closing the question leaves sync off", async () => {
    const { services, f } = server({ appearance: { textSize: { v: "l", t: 5 } } });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Close" }));
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
    expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(0);
  });

  it("syncs only the chosen categories", async () => {
    const { services, f } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    fireEvent.click(screen.getByRole("switch", { name: "Notifications" }));
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    turnOn();
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
    turnOn();
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1);
  });

  it("asks before stopping, says only this browser stops, then deletes the synced settings and says so", async () => {
    const say = vi.fn();
    const { services, f } = server();
    renderWith(<SettingsSyncSection say={say} />, services);
    turnOn();
    fireEvent.click(await screen.findByRole("button", { name: "Stop here and delete synced settings" }));
    const confirm = screen.getByRole("dialog", { name: "Stop settings sync?" });
    expect(confirm.textContent).toMatch(/send their settings again the next time they sync/);
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(f.of("DELETE", "/api/v1/settings-sync")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Stop here and delete synced settings" }));
    fireEvent.click(within(screen.getByRole("dialog", { name: "Stop settings sync?" })).getByRole("button", { name: "Stop and delete" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/settings-sync")).toHaveLength(1));
    await waitFor(() => expect(say).toHaveBeenCalledWith("Settings sync is off in this browser, and the synced settings are deleted"));
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

const WORK = "https://work.example";

/** This browser with one other source, Work; signed in to it unless told otherwise. */
function withWork(signedIn = true, hostedOff = false, held: Docs = {}) {
  localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.example", name: "Work", url: WORK, addedAt: 1 }]));
  if (signedIn) localStorage.setItem("cadenza.source-token.work.example", "ref1");
  const made = server(held);
  made.f.calls.length = 0;
  act(() => {
    made.services.sources.setEnabled(true, "local", hostedOff);
    made.services.sources.setAccount("o_1");
    made.services.sources.start();
  });
  return made;
}

describe("SettingsSyncSection: while a choice to show more in notifications waits", () => {
  it.each([true, false])("says Synced only once it is saved, when notifications sync (%s)", async (notifications) => {
    const { services } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    await screen.findByText(/Synced through .* just now/);
    if (!notifications) fireEvent.click(screen.getByRole("switch", { name: "Notifications" }));
    const answer = Promise.withResolvers<never>();
    const now = { ...DEFAULT_NOTIFICATION_SETTINGS, shows: "who", shows_rev: 1 };
    vi.spyOn(services.client, "call").mockReturnValueOnce(answer.promise);
    let done!: Promise<boolean>;
    act(() => void (done = showsSending(services.client).choose(now, "everything")));
    expect(!!screen.queryByText(/Synced through/)).toBe(!notifications);
    await act(async () => {
      answer.resolve({ ...now, shows: "everything", shows_rev: 2 } as never);
      await done;
    });
    expect(screen.getByText(/Synced through .* just now/)).toBeTruthy();
  });
});

describe("SettingsSyncSection: the source to sync through", () => {
  const work = (made: ReturnType<typeof server>, method: string, path: string) => made.f.of(method, WORK + path);

  it("syncs through another source this browser is signed in to, keeping notification choices on this server", async () => {
    const made = withWork();
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    const pick = screen.getByLabelText<HTMLSelectElement>("Sync through");
    expect([...pick.options].map((o) => o.textContent)).toEqual([`Home (${location.host})`, "Work (work.example)"]);
    fireEvent.change(pick, { target: { value: WORK } });
    expect(document.body.textContent).toContain("your settings are kept on Work (work.example) and nowhere else.");
    turnOn();
    await waitFor(() => expect(work(made, "POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    expect(work(made, "POST", "/api/v1/settings-sync/appearance")).toHaveLength(1);
    expect(made.f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(0);
    expect(made.f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(0);
    expect(made.f.of("GET", "/api/v1/notifications/settings").length).toBeGreaterThan(0);
    expect(work(made, "GET", "/api/v1/notifications/settings")).toHaveLength(0);
    // only plain settings went there, under that source's own sign-in
    const sent = work(made, "POST", "/api/v1/settings-sync/appearance")[0];
    expect(Object.keys((sent?.body as { settings: object }).settings).sort()).toEqual([
      "appearance",
      "font",
      "scheme",
      "style",
      "textSize",
    ]);
    expect(JSON.stringify(sent?.body)).not.toMatch(/ref1|ref2|acc/);
    made.services.sources.stop();
  });

  it("changing the source while on syncs through the new one, and stopping deletes what that source keeps", async () => {
    const made = withWork();
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    turnOn();
    await waitFor(() => expect(made.f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    fireEvent.change(screen.getByLabelText("Sync through"), { target: { value: WORK } });
    await waitFor(() => expect(work(made, "POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    expect(await screen.findByText(/Synced through Work \(work\.example\) just now/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Stop here and delete synced settings" }));
    const confirm = screen.getByRole("dialog", { name: "Stop settings sync?" });
    expect(confirm.textContent).toContain("the settings kept on Work (work.example) are deleted");
    fireEvent.click(within(confirm).getByRole("button", { name: "Stop and delete" }));
    await waitFor(() => expect(work(made, "DELETE", "/api/v1/settings-sync")).toHaveLength(1));
    expect(made.f.of("DELETE", "/api/v1/settings-sync")).toHaveLength(0);
    made.services.sources.stop();
  });

  it("finishes a choice made while adding the source", async () => {
    setSyncChoice({ ...SYNC_OFF, on: true, through: WORK });
    const made = withWork();
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    await waitFor(() => expect(work(made, "POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("true");
    made.services.sources.stop();
  });

  it("stores the settings also when the page asks before settings sync has started", async () => {
    syncThrough("", true);
    const { services, f } = server();
    const view = renderWith(<SettingsSyncSection say={() => {}} />, services);
    const stop = startSettingsSync(services.client, services.sources);
    try {
      await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
      expect(await screen.findByText(/Synced through .* just now/)).toBeTruthy();
    } finally {
      stop();
      view.unmount();
    }
  });

  it("pauses, and says how to go on, while this browser is signed out of the source", () => {
    setSyncChoice({ ...SYNC_OFF, on: true, joined: true, through: WORK });
    const made = withWork(false);
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    expect(screen.getByRole("status").textContent).toBe(
      "Sync is paused: this browser isn't signed in to Work (work.example). Sign in under Settings → Sources, or choose another source.",
    );
    expect(screen.getByLabelText<HTMLSelectElement>("Sync through").selectedOptions[0]?.textContent).toBe(
      "Work (work.example), signed out",
    );
    expect(screen.queryByRole("button", { name: "Stop here and delete synced settings" })).toBeNull();
    expect(made.f.calls.filter((c) => c.url.includes("settings-sync"))).toHaveLength(0);
    made.services.sources.stop();
  });

  it("says that sync waits when the source did not say who signed in there", async () => {
    const made = withWork();
    localStorage.setItem("cadenza.account", "me");
    enterSource("work.example", "person");
    setSyncChoice({ ...SYNC_OFF, on: true, joined: true, through: WORK });
    const call = vi.spyOn(made.services.client, "call").mockRejectedValue(new Error("away"));
    await expect(join(made.services.client, made.services.client, "theirs")).rejects.toThrow();
    const { unmount } = renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    expect(screen.queryByRole("status")).toBeNull();
    unmount();
    enterSource("work.example", undefined);
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    expect(screen.getByRole("status").textContent).toBe(
      "Sync waits until you sign out of Work (work.example) and in again under Settings → Sources.",
    );
    expect(document.body.textContent).not.toContain("Synced through");
    call.mockRestore();
    made.services.sources.stop();
  });

  it("opening the page after someone else signed in at the source sends nothing until they turn sync on", async () => {
    const made = withWork();
    localStorage.setItem("cadenza.account", "me");
    enterSource("work.example", "ana");
    setSyncChoice({ ...SYNC_OFF, through: WORK });
    const first = renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    turnOn();
    await screen.findByText(/Synced through .* just now/);
    first.unmount();
    enterSource("work.example", "ben");
    const stop = startSettingsSync(made.services.client, made.services.sources);
    made.f.calls.length = 0;
    try {
      renderWith(<SettingsSyncSection say={() => {}} />, made.services);
      await act(() => new Promise((done) => setTimeout(done)));
      expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
      expect(screen.getByLabelText<HTMLSelectElement>("Sync through").value).toBe(WORK);
      expect(made.f.calls.filter((c) => c.url.includes("settings-sync"))).toEqual([]);
      // Nothing is kept there for them, and still nothing is sent before they say so.
      expect(screen.getByRole("status").textContent).toBe("Off since somebody else signed in at Work (work.example).");
      expect(screen.getByRole("status").textContent).toBe(PHONE.offSince("Work (work.example)"));
      turnOn();
      const ask = await screen.findByRole("dialog", { name: "Which settings?" });
      expect(ask.textContent).toContain("Work (work.example) has no settings yet.");
      expect(ask.textContent).toContain(PHONE.whoseLine("Work (work.example)", "", true, false));
      expect(within(ask).queryByRole("button", { name: "Use synced settings" })).toBeNull();
      expect(made.f.calls.filter((c) => c.method === "POST" && c.url.includes("settings-sync"))).toEqual([]);
      expect(screen.queryByText(/Off since/)).toBeNull();
      fireEvent.click(within(ask).getByRole("button", { name: "Use this browser's" }));
      await waitFor(() => expect(work(made, "POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    } finally {
      stop();
      made.services.sources.stop();
    }
  });

  /** Work answers as it does, and says who is signed in there. */
  function says(made: ReturnType<typeof server>, who: () => Promise<unknown>) {
    const at = made.services.sources.scope("work.example")!.client;
    const call = at.call.bind(at) as (...a: unknown[]) => Promise<unknown>;
    vi.spyOn(at, "call").mockImplementation(((name: string, ...rest: unknown[]) => (name === "me" ? who() : call(name, ...rest))) as never);
  }

  it("names who is signed in at the other source, above the switch and in the question", async () => {
    const made = withWork(true, false, { appearance: { textSize: { v: "l", t: 1 } } });
    says(made, async () => ({ owner_id: "o_2", role: "member", email: "bee@acme.dev", name: "Bee" }));
    setSyncChoice({ ...SYNC_OFF, through: WORK });
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    const line = await screen.findByText("Signed in at Work (work.example) as Bee");
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    expect(line.compareDocumentPosition(sw) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    turnOn();
    const ask = await screen.findByRole("dialog", { name: "Which settings?" });
    expect(ask.textContent).toContain("Work (work.example), signed in as Bee, has settings from another device.");
    expect(ask.textContent).toContain(PHONE.whoseLine("Work (work.example)", "Bee", false, false));
    expect(line.textContent).toBe(PHONE.signedInAt("Work (work.example)", "Bee"));
    expect(within(ask).getByRole("heading").textContent).toBe(PHONE.whoseSettings);
    expect(within(ask).getByRole("button", { name: PHONE.useSynced })).toBeTruthy();
    made.services.sources.stop();
  });

  it("names nobody while the source can't be reached, and nobody of this server's own", async () => {
    const made = withWork(true, false, { appearance: { textSize: { v: "l", t: 1 } } });
    says(made, () => Promise.reject(new Error("away")));
    setSyncChoice({ ...SYNC_OFF, through: WORK });
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    turnOn();
    const ask = await screen.findByRole("dialog", { name: "Which settings?" });
    expect(ask.textContent).toContain("Work (work.example) has settings from another device.");
    fireEvent.click(within(ask).getByRole("button", { name: "Close" }));
    fireEvent.change(screen.getByLabelText("Sync through"), { target: { value: "" } });
    expect(document.body.textContent).not.toContain("igned in at");
    expect(made.f.of("GET", "/api/v1/me")).toEqual([]);
    made.services.sources.stop();
  });

  it("shows no name of the last person once somebody else signs in there", async () => {
    const made = withWork();
    localStorage.setItem("cadenza.account", "me");
    enterSource("work.example", "ana");
    const next = Promise.withResolvers<unknown>();
    const answers = [Promise.resolve({ owner_id: "ana", name: "Ana" }), next.promise];
    says(made, () => answers.shift()!);
    setSyncChoice({ ...SYNC_OFF, through: WORK });
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    await screen.findByText("Signed in at Work (work.example) as Ana");
    enterSource("work.example", "bee");
    // As when another tab changed the sign-in.
    act(() => made.services.sources.setEnabled(true, "local"));
    expect(screen.queryByText(/Signed in at/)).toBeNull();
    await act(async () => next.resolve({ owner_id: "bee", name: "Bee" }));
    expect(screen.getByText("Signed in at Work (work.example) as Bee")).toBeTruthy();
    made.services.sources.stop();
  });

  it("closes the question when somebody else signs in there meanwhile, and sends nothing", async () => {
    const made = withWork(true, false, { appearance: { textSize: { v: "l", t: 1 } } });
    localStorage.setItem("cadenza.account", "me");
    enterSource("work.example", "ana");
    const answers = ["Ana", "Bee"];
    says(made, async () => ({ owner_id: "o", name: answers.shift() ?? "Bee" }));
    setSyncChoice({ ...SYNC_OFF, through: WORK });
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    await screen.findByText("Signed in at Work (work.example) as Ana");
    turnOn();
    await screen.findByRole("dialog", { name: "Which settings?" });
    enterSource("work.example", "bee");
    act(() => made.services.sources.setEnabled(true, "local"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
    expect(made.f.calls.filter((c) => c.method === "POST" && c.url.includes("settings-sync"))).toEqual([]);
    made.services.sources.stop();
  });

  it("offers Cadenza Hosted in one press: adds it, signs in there, and syncs through it after", () => {
    const made = withWork();
    const signIn = vi.spyOn(made.services.sources.full, "signIn").mockResolvedValue();
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    fireEvent.click(screen.getByRole("button", { name: "Sync through Cadenza Hosted" }));
    const id = sourceId(HOSTED_URL);
    expect(made.services.sources.getState().sources.map((v) => v.source.id)).toContain(id);
    expect(signIn).toHaveBeenCalledWith(id);
    expect(JSON.parse(sessionStorage.getItem("cadenza.source-also") ?? "null")).toEqual({ id, sync: true, publish: false });
    expect(screen.queryByRole("button", { name: "Sync through Cadenza Hosted" })).toBeNull();
    made.services.sources.stop();
  });

  it("never offers Cadenza Hosted when the server turned it off", () => {
    const made = withWork(true, true);
    renderWith(<SettingsSyncSection say={() => {}} />, made.services);
    expect(screen.getByLabelText("Sync through")).toBeTruthy();
    expect(document.body.textContent).not.toMatch(/Hosted|cadenza\.mutex\.solutions/);
    made.services.sources.stop();
  });
});

describe("SettingsSyncSection: how notes start", () => {
  const NOTES = "/api/v1/settings-sync/notes";
  type Sent = { settings: Record<string, { v: unknown; t: number }> };

  it("sends both choices, and a second browser starts its notes the same and shows no notice again", async () => {
    const first = server();
    notesStartPref.set("owner");
    everythingSeenPref.set(true);
    const one = renderWith(<SettingsSyncSection say={() => {}} />, first.services);
    turnOn();
    await waitFor(() => expect(first.f.of("POST", NOTES)).toHaveLength(1));
    const sent = (first.f.of("POST", NOTES)[0]?.body as Sent).settings;
    expect(sent).toMatchObject({ notes_start: { v: "owner" }, everything_seen: { v: true } });
    one.unmount();

    // The second browser: nothing chosen yet.
    setSyncChoice(SYNC_OFF);
    localStorage.clear();
    notesStartPref.set("level");
    everythingSeenPref.set(false);
    localStorage.clear();
    const kept = Object.fromEntries(Object.entries(sent).map(([k, x]) => [k, { ...x, t: Date.now() }]));
    const second = server({ notes: kept }, { notes: kept });
    renderWith(<SettingsSyncSection say={() => {}} />, second.services);
    turnOn();
    fireEvent.click(await screen.findByRole("button", { name: "Use synced settings" }));
    await waitFor(() => expect(notesStartPref.get()).toBe("owner"));
    expect(everythingSeenPref.get()).toBe(true);
  });

  it("syncs a choice made on the note page, and not again when a synced one arrives", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    setSyncChoice({ ...SYNC_OFF, on: true, joined: true });
    const later = { v: true, t: Date.now() + 60_000 };
    const { services, f } = server({}, { notes: { everything_seen: later } });
    const stop = startSettingsSync(services.client, services.sources);
    try {
      await waitFor(() => expect(f.of("POST", NOTES)).toHaveLength(1));
      await waitFor(() => expect(everythingSeenPref.get()).toBe(true));
      await vi.advanceTimersByTimeAsync(3_000);
      expect(f.of("POST", NOTES)).toHaveLength(1);
      act(() => notesStartPref.set("level"));
      await vi.advanceTimersByTimeAsync(1_500);
      await waitFor(() => expect(f.of("POST", NOTES)).toHaveLength(2));
      const sent = (f.of("POST", NOTES)[1]?.body as Sent).settings.notes_start;
      expect(sent?.v).toBe("level");
      expect(sent?.t).toBeGreaterThan(0);
    } finally {
      stop();
      vi.useRealTimers();
    }
  });

  it("writes down that agents see the title when another device chose it, so a later default does not undo it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    localStorage.removeItem("cadenza.notes.start");
    setSyncChoice({ ...SYNC_OFF, on: true, joined: true });
    const chosen = { notes_start: { v: "level", t: 5 } };
    const { services } = server({ notes: chosen }, { notes: chosen });
    const stop = startSettingsSync(services.client, services.sources);
    try {
      await waitFor(() => expect(localStorage.getItem("cadenza.notes.start")).toBe("level"));
      expect(notesStartPref.get()).toBe("level");
    } finally {
      stop();
      notesStartPref.set("owner");
      vi.useRealTimers();
    }
  });

  it("asks nothing about notes of a server from before them, and syncs the rest", async () => {
    const { services, f } = server({}, {}, ["editing"]);
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/notifications")).toHaveLength(1));
    expect(await screen.findByText(/just now/)).toBeTruthy();
    expect(f.calls.filter((c) => c.url.includes("settings-sync/notes"))).toEqual([]);
  });

  it("names the version whose servers hold the choice", async () => {
    const { services } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    expect(await screen.findByText(/Needs a server on 0\.3\.7 or newer\./)).toBeTruthy();
  });
});

it.each([true, false])("cancelling a change of source keeps the previous one (new source: %s)", async (newSource) => {
  setSyncChoice({ ...SYNC_OFF, on: true, joined: true });
  const made = withWork(true, false, { appearance: { textSize: { v: "l", t: 1 } } });
  if (newSource) syncThrough(WORK, true);
  renderWith(<SettingsSyncSection say={() => {}} />, made.services);
  if (!newSource) fireEvent.change(screen.getByLabelText("Sync through"), { target: { value: WORK } });
  const ask = await screen.findByRole("dialog", { name: "Which settings?" });
  fireEvent.click(within(ask).getByRole("button", { name: "Close" }));
  expect(JSON.parse(localStorage.getItem("cadenza.settings-sync")!)).toMatchObject({ on: true, through: "", joined: true });
  made.services.sources.stop();
});
