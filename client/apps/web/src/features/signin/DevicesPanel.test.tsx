import { fireEvent, screen, waitFor } from "@testing-library/react";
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
  it("says which device approved one by code", async () => {
    const devices = [device(0, true), { ...device(1), approved_by: "Browser 0" }];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel />, services);
    expect(await screen.findByText(/approved by code on Browser 0/)).toBeTruthy();
  });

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

  it("approves a new phone by the code it shows, after showing what asked", async () => {
    const found = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", where: "203.0.113.7", created_at: Date.now(), expires: 0 };
    const { services, f } = makeServices({
      "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true)] } }),
      "POST /api/v1/trusted-devices/lookup": () => ({ body: found }),
      "POST /api/v1/trusted-devices/approve": () => ({ body: {} }),
    });
    renderWith(<DevicesPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve a phone or browser" }));
    const approve = () => screen.queryByRole("button", { name: "Approve" });
    expect(approve()).toBeNull();
    fireEvent.change(screen.getByLabelText("Code on the new device"), { target: { value: " kq7-4xm " } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("heading", { name: "Approve this device?" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/trusted-devices/lookup")[0]!.body).toEqual({ code: "kq7-4xm" });
    expect(screen.getByText(/It calls itself “Fold”/)).toBeTruthy();
    expect(screen.getByText("KQ7-4XM")).toBeTruthy();
    expect(screen.getByText(/This server saw a phone ask .*, from 203\.0\.113\.7\./)).toBeTruthy();
    expect(screen.getByText(/Only approve a device you have in your hand/)).toBeTruthy();
    fireEvent.click(approve()!);
    expect(await screen.findByText("Fold is signed in to your account")).toBeTruthy();
    expect(f.of("POST", "/api/v1/trusted-devices/approve")[0]!.body).toEqual({ code: "KQ7-4XM" });
    await waitFor(() => expect(f.of("GET", "/api/v1/auth/devices").length).toBeGreaterThan(1));
  });

  it("denies a device, and says when no device shows that code", async () => {
    let known = false;
    const found = { id: "r1", name: "Firefox on Linux", code: "KQ7-4XM", kind: "browser", created_at: Date.now(), expires: 0 };
    const { services, f } = makeServices({
      "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true)] } }),
      "POST /api/v1/trusted-devices/lookup": () =>
        known ? { body: found } : { status: 404, body: { error: { kind: "not_found", message: "no device is showing that code" } } },
      "POST /api/v1/trusted-devices/deny": () => ({ body: {} }),
    });
    renderWith(<DevicesPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve a phone or browser" }));
    fireEvent.change(screen.getByLabelText("Code on the new device"), { target: { value: "AAA-AAA" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("No device is showing that code.")).toBeTruthy();
    known = true;
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(await screen.findByRole("button", { name: "Deny" }));
    expect(await screen.findByText("Denied. Firefox on Linux can't sign in")).toBeTruthy();
    expect(f.of("POST", "/api/v1/trusted-devices/deny")[0]!.body).toEqual({ code: "KQ7-4XM" });
  });
});
