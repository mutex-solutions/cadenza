import { screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const seen = vi.hoisted(() => ({ loaded: 0 }));
vi.mock("../../keys/KeySettings.tsx", async (actual) => {
  seen.loaded++;
  return await actual();
});

function open(features: string[], section: string) {
  const { services } = makeServices(
    settingsRoutes({
      "GET /api/v1/me": () => ({ body: { owner_id: "o_1", role: "owner", email: "lan@example.com", name: "Lan", mode: "local" } }),
      "GET /api/v1/version": () => ({ body: { server: "1.2.3", api: 1, mode: "local", setup_needed: false, features } }),
      "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }),
    }),
  );
  services.client = { ...services.client, baseUrl: "https://cadenza.example.com" };
  return renderWith(<SettingsPage params={{ "*": section }} />, services);
}

it("loads the code of the screens about keys only once the server offers them", async () => {
  const off = open(["share"], "server");
  expect(await screen.findByRole("link", { name: /^Server/ })).toBeTruthy();
  expect(seen.loaded).toBe(0);
  off.unmount();
  open(["agent-keys-v2"], "agent-keys");
  expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
  expect(seen.loaded).toBe(1);
});
