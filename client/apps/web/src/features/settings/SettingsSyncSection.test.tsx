import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { applyTextSize, textSizePref } from "../../app/prefs.ts";
import { setSyncChoice } from "../../app/settingsSync.ts";
import { SYNC_OFF } from "@cadenza/app-state";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

afterEach(() => {
  setSyncChoice(SYNC_OFF);
  localStorage.clear();
  textSizePref.set("m");
  applyTextSize("m");
});

const DEFAULT_NOTIFICATION_SETTINGS = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

type Doc = Record<string, { v: unknown; t: number; by?: string }>;

/** A server with nothing synced yet, unless held says otherwise; merges answer with merged. */
function server(held: { appearance?: Doc; notifications?: Doc } = {}, merged: { appearance?: Doc; notifications?: Doc } = {}) {
  let prefs = { ...DEFAULT_NOTIFICATION_SETTINGS };
  return makeServices({
    "GET /api/v1/settings-sync/appearance": () => ({ body: { settings: held.appearance ?? {} } }),
    "GET /api/v1/settings-sync/notifications": () => ({ body: { settings: held.notifications ?? {} } }),
    "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: merged.appearance ?? {} } }),
    "POST /api/v1/settings-sync/notifications": () => ({ body: { settings: merged.notifications ?? {} } }),
    "GET /api/v1/notifications/settings": () => ({ body: prefs }),
    "POST /api/v1/notifications/settings": (r) => {
      prefs = r.body as typeof prefs;
      return { body: prefs };
    },
    "DELETE /api/v1/settings-sync": () => ({ body: {} }),
  });
}

const turnOn = () => fireEvent.click(screen.getByRole("switch", { name: "Sync this browser's settings" }));

describe("SettingsSyncSection", () => {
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

  it("says which source it syncs through and that the phone can sync through Cadenza Hosted", () => {
    const { services } = server();
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    expect(document.body.textContent).toContain(`Syncs through ${location.host}`);
    expect(document.body.textContent).toMatch(/can sync through any source it is signed in to, Cadenza Hosted included/);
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

  it("the first time, asks whose settings to use when the server holds different ones; other devices' win by default", async () => {
    const say = vi.fn();
    const { services, f } = server({ appearance: { textSize: { v: "l", t: 5 } } }, { appearance: { textSize: { v: "l", t: 5 } } });
    renderWith(<SettingsSyncSection say={say} />, services);
    turnOn();
    const ask = await screen.findByRole("dialog", { name: "Which settings should this browser use?" });
    expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Use the settings from your other devices" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const sent = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { t: number }> };
    expect(sent.settings.textSize?.t).toBe(0);
    await waitFor(() => expect(textSizePref.get()).toBe("l"));
    expect(say).toHaveBeenCalledWith("This browser now uses your synced settings");
  });

  it("can replace the synced settings with this browser's", async () => {
    const { services, f } = server({ appearance: { textSize: { v: "l", t: 5 } } });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    turnOn();
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Use this device's settings" }));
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
