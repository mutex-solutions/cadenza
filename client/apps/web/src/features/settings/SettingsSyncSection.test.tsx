import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { setSyncChoice } from "../../app/settingsSync.ts";
import { SYNC_OFF } from "@cadenza/app-state";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

afterEach(() => setSyncChoice(SYNC_OFF));

describe("SettingsSyncSection", () => {
  it("is off until turned on, then sends this browser's appearance and can delete it everywhere", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/settings-sync/appearance": () => ({ body: { settings: {} } }),
      "DELETE /api/v1/settings-sync": () => ({ body: {} }),
    });
    renderWith(<SettingsSyncSection />, services);
    const sw = screen.getByRole("switch", { name: "Sync this browser's settings" });
    expect(sw.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(sw);
    await waitFor(() => expect(f.of("POST", "/api/v1/settings-sync/appearance")).toHaveLength(1));
    const body = f.of("POST", "/api/v1/settings-sync/appearance")[0]?.body as { settings: Record<string, { by: string }> };
    expect(Object.keys(body.settings).sort()).toEqual(["appearance", "font", "scheme", "style", "textSize"]);
    expect(body.settings.font?.by).toBe("browser");
    fireEvent.click(await screen.findByRole("button", { name: "Stop everywhere and delete synced settings" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/settings-sync")).toHaveLength(1));
    expect(screen.getByRole("switch", { name: "Sync this browser's settings" }).getAttribute("aria-checked")).toBe("false");
  });
});
