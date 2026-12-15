import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { NotificationSettings as Settings } from "@cadenza/core";
import { NotificationSettings } from "../features/notifications/NotificationSettings.tsx";
import { makeServices, renderWith } from "./helpers.tsx";

const defaults: Settings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

function setup(initial: Settings = defaults, fail = false) {
  let saved = initial;
  const { services, f } = makeServices({
    "GET /v1/notifications/settings": () => ({ body: saved }),
    "POST /v1/notifications/settings": (c) => {
      if (fail) return { status: 400, body: { error: { kind: "invalid", message: "quiet hours must start and end at different times" } } };
      saved = c.body as Settings;
      return { body: saved };
    },
  });
  renderWith(<NotificationSettings />, services);
  return { f, saved: () => saved };
}

describe("notification settings", () => {
  it("shows each kind, private titles on and quiet hours off by default", async () => {
    setup();
    expect(await screen.findByRole("switch", { name: /When an agent asks a question/ })).toHaveProperty("checked", true);
    expect(screen.getByRole("switch", { name: /When an agent wants your OK/ })).toHaveProperty("checked", true);
    expect(screen.getByText("The notification opens the request. It never approves it.")).toBeTruthy();
    expect(screen.getByRole("switch", { name: /Private titles/ })).toHaveProperty("checked", true);
    expect(screen.getByRole("switch", { name: /Quiet hours/ })).toHaveProperty("checked", false);
    expect(screen.getByText("Share requests from people you haven't accepted never notify.")).toBeTruthy();
  });

  it("saves a kind turned off", async () => {
    const s = setup();
    fireEvent.click(await screen.findByRole("switch", { name: /When an agent publishes something/ }));
    await waitFor(() => expect(s.saved().publish).toBe(false));
    expect(s.saved().question).toBe(true);
  });

  it("turns quiet hours on with the browser's time zone and changes their times", async () => {
    const s = setup();
    fireEvent.click(await screen.findByRole("switch", { name: /Quiet hours/ }));
    expect(await screen.findByText("22:00 to 07:00. You get one summary when they end.")).toBeTruthy();
    expect(s.saved().quiet.on).toBe(true);
    expect(s.saved().quiet.tz).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
    fireEvent.change(screen.getByLabelText("From"), { target: { value: "23:30" } });
    await waitFor(() => expect(s.saved().quiet.start).toBe("23:30"));
  });

  it("puts a switch back and explains when saving fails", async () => {
    setup(defaults, true);
    const sw = await screen.findByRole("switch", { name: /Private titles/ });
    fireEvent.click(sw);
    expect(await screen.findByText("quiet hours must start and end at different times")).toBeTruthy();
    expect(screen.getByRole("switch", { name: /Private titles/ })).toHaveProperty("checked", true);
  });
});
