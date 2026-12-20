import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { applyTextSize, textSizePref } from "../../app/prefs.ts";
import { setSyncChoice } from "../../app/settingsSync.ts";
import { SYNC_OFF } from "@cadenza/app-state";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

afterEach(() => {
  setSyncChoice(SYNC_OFF);
  textSizePref.set("m");
  applyTextSize("m");
});

describe("SettingsSyncSection", () => {
  it("is off until turned on, then sends this browser's appearance", async () => {
    const { services, f } = makeServices({ "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: {} } }) });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    expect(sw.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(sw);
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const body = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { by: string }> };
    expect(Object.keys(body.settings).sort()).toEqual(["appearance", "font", "scheme", "style", "textSize"]);
    expect(body.settings.font?.by).toBe("browser");
  });

  it("applies a synced text size at once, without a reload", async () => {
    const { services } = makeServices({
      "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: { textSize: { v: "l", t: Date.now() + 60_000 } } } }),
    });
    renderWith(<SettingsSyncSection say={() => {}} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Sync this browser's settings" }));
    await waitFor(() => expect(document.documentElement.dataset.textSize).toBe("l"));
    expect(textSizePref.get()).toBe("l");
  });

  it("asks before stopping, says only this browser stops, then deletes the synced settings and says so", async () => {
    const say = vi.fn();
    const { services, f } = makeServices({
      "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: {} } }),
      "DELETE /api/v1/settings-sync": () => ({ body: {} }),
    });
    renderWith(<SettingsSyncSection say={say} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Sync this browser's settings" }));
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
