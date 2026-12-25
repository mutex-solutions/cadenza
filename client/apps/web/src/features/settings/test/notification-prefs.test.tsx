import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const DEFAULTS: NotificationSettings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};
const ownRelay = { body: { providers: ["relay"], relay_url: "https://push.example.com" } };

/** Opens the settings on a server that keeps what it is sent; another tab changes them through server.kept. */
function open(pushConfig: () => object | Promise<object>, start = DEFAULTS) {
  const server = { kept: start, saves: 0 };
  const { services } = makeServices(
    settingsRoutes({
      "GET /api/v1/push/config": pushConfig as () => { body: unknown },
      "GET /api/v1/notifications/settings": () => ({ body: server.kept }),
      "POST /api/v1/notifications/settings": (req) => {
        server.kept = req.body as NotificationSettings;
        server.saves++;
        return { body: server.kept };
      },
    }),
  );
  renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
  return server;
}

describe("Settings → Notifications: kinds, private titles and quiet hours", () => {
  it("saves each switch on the server and says what changed", async () => {
    const saved: NotificationSettings[] = [];
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/push/config": () => ({ body: { providers: ["relay"], relay_url: "https://push.example.com" } }),
        "GET /api/v1/notifications/settings": () => ({ body: saved.at(-1) ?? DEFAULTS }),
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

    expect(await screen.findByText(/If you turn this off, titles pass through this server's relay and Apple or Google\.$/)).toBeTruthy();

    fireEvent.click(privateTitles);
    expect(await screen.findByText("Titles show on the lock screen")).toBeTruthy();
    expect(saved[0]?.private_titles).toBe(false);
    expect(
      screen.getByText(
        "Titles show on the lock screen: the agent's short title, never its work. They pass through this server's relay and Apple or Google.",
      ),
    ).toBeTruthy();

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

  it("can't turn Private titles off before it says who carries the titles", async () => {
    const answer = Promise.withResolvers<void>();
    const server = open(() => answer.promise.then(() => ownRelay));
    const sw = await screen.findByRole("switch", { name: "Private titles" });
    expect(screen.queryByText(/relay/)).toBeNull();
    fireEvent.click(sw);
    expect((sw as HTMLButtonElement).disabled).toBe(true);
    answer.resolve();
    await screen.findByText(/If you turn this off, titles pass through this server's relay/);
    expect(server.saves).toBe(0);
    fireEvent.click(sw);
    expect(await screen.findByText(/They pass through this server's relay/)).toBeTruthy();
    expect(server.kept.private_titles).toBe(false);
  });

  it("names our relay and still works when the server can't say who carries the titles", async () => {
    const server = open(() => Promise.reject(new Error("no answer")));
    await screen.findByText(/If you turn this off, titles pass through our relay/);
    fireEvent.click(screen.getByRole("switch", { name: "Private titles" }));
    expect(await screen.findByText(/They pass through our relay/)).toBeTruthy();
    expect(server.kept.private_titles).toBe(false);
  });

  it("changing one switch keeps what another tab changed meanwhile", async () => {
    const server = open(() => ownRelay, { ...DEFAULTS, private_titles: false });
    await screen.findByText(/They pass through this server's relay/);
    const quiet = await screen.findByRole("switch", { name: "Quiet hours" });
    server.kept = { ...DEFAULTS, publish: false };
    fireEvent.click(quiet);
    expect(await screen.findByText("Quiet hours on: 22:00 to 07:00")).toBeTruthy();
    expect(server.kept).toMatchObject({ private_titles: true, publish: false, quiet: { on: true } });
    expect(screen.getByRole("switch", { name: "Private titles" }).getAttribute("aria-checked")).toBe("true");
  });

  it("saving one quiet time keeps the other one that another device changed meanwhile", async () => {
    const quiet = { ...DEFAULTS.quiet, on: true };
    const server = open(() => ownRelay, { ...DEFAULTS, quiet });
    const end = await screen.findByLabelText("End time");
    server.kept = { ...DEFAULTS, quiet: { ...quiet, start: "23:30" } };
    fireEvent.change(end, { target: { value: "06:15" } });
    fireEvent.click(screen.getByRole("button", { name: "Save times" }));
    await waitFor(() => expect(server.kept.quiet.end).toBe("06:15"));
    expect(server.kept.quiet.start).toBe("23:30");
  });
});
