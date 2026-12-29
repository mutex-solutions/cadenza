import { screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { NotificationsSection } from "./NotificationsSection.tsx";
import { settingsRoutes } from "./test/fixtures.ts";

afterEach(() => localStorage.removeItem("cadenza.device"));

it("recognizes this browser when it is the only registered device", async () => {
  localStorage.setItem("cadenza.device", "here");
  const { services } = makeServices(
    settingsRoutes({
      "GET /api/v1/devices": () => ({ body: { devices: [{ id: "here", name: "Desk", provider: "web" }] } }),
    }),
  );
  renderWith(<NotificationsSection say={vi.fn()} />, services);
  expect((await screen.findByRole("button", { name: "Remove Desk" })).closest("li")?.textContent).toContain("Desk (this browser)");
});
