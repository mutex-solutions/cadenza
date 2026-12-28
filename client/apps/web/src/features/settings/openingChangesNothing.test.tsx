/** Every section of Settings, opened with a server that answers all it asks: a person who only looks changes nothing. */
import { act, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { settingsGroups } from "./sections.ts";
import SettingsPage from "./SettingsPage.tsx";
import { settingsRoutes } from "./test/fixtures.ts";

const sections = ["local", "public"].flatMap((mode) =>
  settingsGroups({ name: "homelab", mode, notifications: true, pictures: true, sources: true, keys: { title: "Keys", hint: "" } }).flatMap(
    (g) => g.sections.map((s) => [s.key, mode] as const),
  ),
);

it.each(sections)("opening %s changes nothing on a %s server", async (section, mode) => {
  const version = {
    server: "0.3.17",
    api: 1,
    mode,
    features: ["pictures", "one-setting", "notes"],
    share_hosts: true,
    push: { web: true },
  };
  const { services, f } = makeServices(
    settingsRoutes({
      "GET /api/v1/version": () => ({ body: version }),
      "GET /api/v1/me": () => ({ body: { owner_id: "o_1", role: "owner", email: "", name: "" } }),
      "GET /api/v1/auth/settings": () => ({ body: { home_password: false } }),
      "GET /api/v1/settings/pictures": () => ({ body: { keep_sharp: false } }),
    }),
  );
  renderWith(<SettingsPage params={{ "*": section }} />, services);
  await screen.findAllByRole("heading");
  await act(async () => void (await new Promise((done) => setTimeout(done, 50))));
  // The person comes back to the tab.
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    window.dispatchEvent(new Event("online"));
    document.dispatchEvent(new Event("visibilitychange"));
    await new Promise((done) => setTimeout(done, 50));
  });
  expect(f.calls.length).toBeGreaterThan(0);
  expect(f.calls.filter((c) => c.method !== "GET").map((c) => `${c.method} ${c.url}`)).toEqual([]);
});
