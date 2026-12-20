import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";

const device = (i: number, current = false) => ({
  id: `d${i}`,
  name: `Browser ${i}`,
  kind: "browser",
  method: "password",
  current,
  created_at: 1_700_000_000_000,
  last_used_at: 1_700_000_000_000,
});

describe("Signed-in devices", () => {
  it("shows this device first and folds a long list behind Show N more", async () => {
    const devices = [...Array.from({ length: 9 }, (_, i) => device(i + 1)), device(0, true)];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel />, services);
    const more = await screen.findByRole("button", { name: "Show 4 more" });
    const list = screen.getByRole("list", { name: "Phones and browsers signed in" });
    expect(list.querySelector(".set-ink")?.textContent).toBe("Browser 0");
    fireEvent.click(more);
    expect(screen.getByText("Browser 9")).toBeTruthy();
  });
});
