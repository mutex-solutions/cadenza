import { screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ServicesProvider } from "../../app/services.tsx";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import SettingsPage from "./SettingsPage.tsx";
import { settingsRoutes } from "./test/fixtures.ts";

afterEach(() => {
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});

it("a section already on the screen stays where you scrolled it when the server says what it can do", async () => {
  const scrollTo = vi.fn();
  vi.stubGlobal("scrollTo", scrollTo);
  history.replaceState(null, "", "/settings/clients");
  const heard = Promise.withResolvers<void>();
  const { services } = makeServices(
    settingsRoutes({
      "GET /api/v1/version": async () => {
        await heard.promise;
        return {
          body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, mode: "local" },
        };
      },
    }),
  );
  const page = renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
  await screen.findByText(/^What has access to/);
  scrollTo.mockClear();
  heard.resolve();
  await screen.findByRole("heading", { name: "Browsers" });
  expect(scrollTo).not.toHaveBeenCalled();
  // Another section still opens at its top.
  history.replaceState(null, "", "/settings/appearance");
  page.rerender(
    <ServicesProvider value={services}>
      <SettingsPage params={{ "*": "appearance" }} />
    </ServicesProvider>,
  );
  await waitFor(() => expect(scrollTo).toHaveBeenCalledWith(0, 0));
});
