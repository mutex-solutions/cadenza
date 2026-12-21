import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

describe("Settings → Data", () => {
  it("shows the retention setting and changes it", async () => {
    const { services, f } = makeServices(
      settingsRoutes({ "POST /api/v1/retention": (c) => ({ body: { ...(c.body as object), grace_days: 7 } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    const data = await screen.findByRole("radiogroup", { name: "Keep archived artifacts" });
    const forever = within(data).getByRole("radio", { name: "Keep archived forever" });
    await screen.findByText(/removed for good after 7 days/);
    expect(forever.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(within(data).getByRole("radio", { name: "30 days" }));
    expect(await screen.findByText("Archived artifacts are deleted after 30 days")).toBeTruthy();
    expect(within(data).getByRole("radio", { name: "30 days" }).getAttribute("aria-checked")).toBe("true");
    expect(f.calls.find((c) => c.url.endsWith("/api/v1/retention") && c.method === "POST")?.body).toEqual({ archived_days: 30 });
  });
});
