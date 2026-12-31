import { act, fireEvent, screen, waitFor } from "@testing-library/react";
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
  shows: "who",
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

describe("Settings → Notifications: kinds, what they show and quiet hours", () => {
  it("reads another browser's changes on focus", async () => {
    const server = open(() => ownRelay);
    const publish = await screen.findByRole("switch", { name: "When an agent publishes a page" });
    server.kept = { ...DEFAULTS, publish: false };
    await act(async () => {
      window.dispatchEvent(new Event("focus"));
    });
    expect(publish.getAttribute("aria-checked")).toBe("false");
  });

  it("saves each choice on the server and says what changed", async () => {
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
    expect(((await screen.findByRole("radio", { name: /^Who and where/ })) as HTMLInputElement).checked).toBe(true);
    expect(screen.getByText("Share requests from people you haven't accepted never notify.")).toBeTruthy();
    expect(screen.getByText("The notification opens the request. It never approves it.")).toBeTruthy();

    expect(await screen.findByText("This server's relay and Apple or Google can read what a notification shows.")).toBeTruthy();
    // Each choice says it in the words a phone gets.
    expect(screen.getByRole("radio", { name: "Who and where Claude Code asks a question On “laptop”." })).toBeTruthy();

    fireEvent.click(screen.getByRole("radio", { name: /^Everything/ }));
    expect(await screen.findByText("Notifications show everything")).toBeTruthy();
    expect(saved[0]).toMatchObject({ shows: "everything", private_titles: false });
    expect((screen.getByRole("radio", { name: /^Everything/ }) as HTMLInputElement).checked).toBe(true);

    fireEvent.click(screen.getByRole("switch", { name: "Quiet hours" }));
    expect(await screen.findByText("22:00 to 07:00. You get one summary when they end.")).toBeTruthy();
    expect(saved[1]?.quiet.on).toBe(true);

    fireEvent.click(screen.getByRole("switch", { name: "When an agent publishes a page" }));
    await waitFor(() => expect(saved[2]?.publish).toBe(false));
    fireEvent.change(screen.getByLabelText("From"), { target: { value: "21:30" } });
    fireEvent.change(screen.getByLabelText("Until"), { target: { value: "06:45" } });
    fireEvent.click(screen.getByRole("button", { name: "Save times" }));
    await waitFor(() => expect(saved[3]?.quiet).toMatchObject({ on: true, start: "21:30", end: "06:45" }));
  });

  it("the last pick counts, also while an earlier one is still being saved", async () => {
    const saved: NotificationSettings[] = [];
    let answer = () => {};
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/push/config": () => ownRelay,
        "GET /api/v1/notifications/settings": () => ({ body: saved.at(-1) ?? DEFAULTS }),
        "POST /api/v1/notifications/settings": async (req) => {
          const body = req.body as NotificationSettings;
          if (saved.length === 0) await new Promise<void>((done) => (answer = done));
          saved.push(body);
          return { body };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    await screen.findByText("This server's relay and Apple or Google can read what a notification shows.");
    fireEvent.click(screen.getByRole("radio", { name: /^Everything/ }));
    await waitFor(() => expect(screen.getByRole("group", { name: "Preview" }).getAttribute("aria-busy")).toBe("true"));
    const nothing = screen.getByRole("radio", { name: /^No names/ }) as HTMLInputElement;
    fireEvent.click(nothing);
    expect(nothing.checked).toBe(true);
    answer();
    await waitFor(() => expect(saved.map((s) => s.shows)).toEqual(["everything", "nothing"]));
    expect(await screen.findByText(/^Notifications show no names/)).toBeTruthy();
    expect(nothing.checked).toBe(true);
  });

  it("shows what is saved again when a pick can't be saved", async () => {
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/push/config": () => ownRelay,
        "GET /api/v1/notifications/settings": () => ({ body: DEFAULTS }),
        "POST /api/v1/notifications/settings": () => ({
          status: 400,
          body: { error: { kind: "invalid", message: "That choice is gone" } },
        }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    await screen.findByText("This server's relay and Apple or Google can read what a notification shows.");
    fireEvent.click(screen.getByRole("radio", { name: /^Everything/ }));
    expect(await screen.findByText(/That choice is gone/)).toBeTruthy();
    await waitFor(() => expect((screen.getByRole("radio", { name: /^Who and where/ }) as HTMLInputElement).checked).toBe(true));
  });

  it("can't show more before it says who can read it on the way", async () => {
    const answer = Promise.withResolvers<void>();
    const server = open(() => answer.promise.then(() => ownRelay), { ...DEFAULTS, shows: "nothing" });
    const more = (await screen.findByRole("radio", { name: /^Who and where/ })) as HTMLInputElement;
    expect(screen.queryByText(/relay/)).toBeNull();
    expect(more.disabled).toBe(true);
    answer.resolve();
    await screen.findByText(/^This server's relay/);
    fireEvent.click(more);
    await waitFor(() => expect(server.kept).toMatchObject({ shows: "who", private_titles: true }));
  });

  it("names our relay and still works when the server can't say who reads it", async () => {
    const server = open(() => Promise.reject(new Error("no answer")));
    await screen.findByText(/^Our relay and Apple or Google can read/);
    fireEvent.click(screen.getByRole("radio", { name: /^Everything/ }));
    await waitFor(() => expect(server.kept.private_titles).toBe(false));
  });

  it("offers an older server the two choices it knows, and saves private titles there", async () => {
    const { shows: _, ...older } = DEFAULTS;
    const server = open(() => ownRelay, older);
    await screen.findByText(/^This server's relay/);
    expect(screen.getAllByRole("radio")).toHaveLength(2);
    // What that server really sends, not what a newer one starts with.
    expect((screen.getByRole("radio", { name: /^No names An agent asks a question/ }) as HTMLInputElement).checked).toBe(true);
    fireEvent.click(screen.getByRole("radio", { name: /^Everything/ }));
    expect(screen.getByText("Saving…")).toBeTruthy();
    await waitFor(() => expect(server.kept).toEqual({ ...older, private_titles: false }));
    await waitFor(() => expect(screen.queryByText("Saving…")).toBeNull());
  });

  it("changing one switch keeps what another tab changed meanwhile", async () => {
    const server = open(() => ownRelay, { ...DEFAULTS, shows: "everything", private_titles: false });
    const quiet = await screen.findByRole("switch", { name: "Quiet hours" });
    server.kept = { ...DEFAULTS, publish: false };
    fireEvent.click(quiet);
    expect(await screen.findByText("Quiet hours on: 22:00 to 07:00")).toBeTruthy();
    expect(server.kept).toMatchObject({ shows: "who", private_titles: true, publish: false, quiet: { on: true } });
    expect((screen.getByRole("radio", { name: /^Who and where/ }) as HTMLInputElement).checked).toBe(true);
  });

  it("saving one quiet time keeps the other one that another device changed meanwhile", async () => {
    const quiet = { ...DEFAULTS.quiet, on: true };
    const server = open(() => ownRelay, { ...DEFAULTS, quiet });
    const end = await screen.findByLabelText("Until");
    server.kept = { ...DEFAULTS, quiet: { ...quiet, start: "23:30" } };
    fireEvent.change(end, { target: { value: "06:15" } });
    fireEvent.click(screen.getByRole("button", { name: "Save times" }));
    await waitFor(() => expect(server.kept.quiet.end).toBe("06:15"));
    expect(server.kept.quiet.start).toBe("23:30");
  });
});
