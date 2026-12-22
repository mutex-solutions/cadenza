import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

describe("Settings → Notifications: kinds, private titles and quiet hours", () => {
  it("saves each switch on the server and says what changed", async () => {
    const saved: NotificationSettings[] = [];
    const { services } = makeServices(
      settingsRoutes({
        "POST /api/v1/notifications/settings": (req) => {
          const body = req.body as NotificationSettings;
          saved.push(body);
          return { body };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    const privateTitles = await screen.findByRole("switch", { name: "Private titles" });
    expect(privateTitles.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("Share requests from people you haven't accepted never notify.")).toBeTruthy();
    expect(screen.getByText("The notification opens the request. It never approves it.")).toBeTruthy();

    fireEvent.click(privateTitles);
    expect(await screen.findByText("Titles show on the lock screen")).toBeTruthy();
    expect(saved[0]?.private_titles).toBe(false);
    expect(screen.getByText("Titles show on the lock screen: the agent's short title, never its work.")).toBeTruthy();

    fireEvent.click(screen.getByRole("switch", { name: "Quiet hours" }));
    expect(await screen.findByText("22:00 to 07:00. You get one summary when they end.")).toBeTruthy();
    expect(saved[1]?.quiet.on).toBe(true);

    fireEvent.click(screen.getByRole("switch", { name: "When an agent publishes something" }));
    await waitFor(() => expect(saved[2]?.publish).toBe(false));
    fireEvent.change(screen.getByLabelText("Start time"), { target: { value: "21:30" } });
    fireEvent.change(screen.getByLabelText("End time"), { target: { value: "06:45" } });
    fireEvent.click(screen.getByRole("button", { name: "Save times" }));
    await waitFor(() => expect(saved[3]?.quiet).toMatchObject({ on: true, start: "21:30", end: "06:45" }));
  });
});
