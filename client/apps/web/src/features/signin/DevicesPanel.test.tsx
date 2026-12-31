import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { S } from "@cadenza/strings";
import { makeServices, press, renderWith } from "../../app/test/helpers.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";

const say = vi.fn();

const device = (i: number, current = false) => ({
  id: `d${i}`,
  name: `Browser ${i}`,
  kind: "browser",
  method: "password",
  current,
  created_at: 1_700_000_000_000,
  last_used_at: 1_700_000_000_000,
});

describe("Settings → Devices on a source people sign in to", () => {
  it("offers sign-out only for devices this sign-in may end", async () => {
    const devices = [device(0, true), { ...device(1), end_refused: true }, device(2)];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices, end_others_refused: true } }) });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByRole("button", { name: "Sign out Browser 2" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out Browser 1" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out everywhere else" })).toBeNull();
    expect(screen.getByText(S.settings.signsOutOnlyOwn)).toBeTruthy();
  });

  it("says nothing of the sort where every device can be signed out", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true), device(1)] } }) });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByRole("button", { name: "Sign out Browser 1" })).toBeTruthy();
    expect(screen.queryByText(/approved with a code/)).toBeNull();
  });

  it("lists phones and browsers apart, by the name each one has, with this browser first", async () => {
    const devices = [
      { ...device(1), name: "Firefox on Linux", where: "203.0.113.7" },
      { ...device(2), name: "Pixel 9 (Cadenza app)", kind: "app" },
      { ...device(3), name: "Galaxy S24 (Cadenza app)" },
      { ...device(0, true), name: "Chrome on macOS" },
    ];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel say={say} />, services);
    const names = (list: HTMLElement) => [...list.querySelectorAll(".set-ink")].map((n) => n.textContent);
    const phones = await screen.findByRole("list", { name: "Phones" });
    await waitFor(() => expect(names(phones)).toEqual(["Pixel 9 (Cadenza app)", "Galaxy S24 (Cadenza app)"]));
    const browsers = screen.getByRole("list", { name: "Browsers" });
    expect(names(browsers)).toEqual(["This browser", "Firefox on Linux"]);
    expect(within(browsers).getByText(/^Chrome on macOS · /)).toBeTruthy();
    expect(within(browsers).queryByRole("button", { name: "Sign out Chrome on macOS" })).toBeNull();
    expect(within(phones).getByRole("button", { name: "Sign out Pixel 9 (Cadenza app)" })).toBeTruthy();
  });

  it("lists every phone, however many browsers signed in after it", async () => {
    const phone = { ...device(9), name: "Pixel 9", kind: "app" };
    const devices = [...Array.from({ length: 6 }, (_, i) => device(i, i === 0)), phone];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText("Pixel 9")).toBeTruthy();
    expect(screen.queryByText("No phone yet.")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Show / })).toBeNull();
  });

  it("shows no empty Phones list when the devices can't be loaded", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/devices": () => ({ status: 500, body: { error: { kind: "internal", message: "It broke." } } }),
    });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText("It broke.")).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Phones" })).toBeNull();
    expect(screen.getByRole("button", { name: "Approve device" })).toBeTruthy();
  });

  it("lists an approved phone once it collects its sign-in", async () => {
    let devices: object[] = [device(0, true)];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    let changed = (_: { kind: string }) => {};
    const onChange: typeof services.onChange = (f) => {
      changed = f as typeof changed;
      return () => {};
    };
    renderWith(<DevicesPanel say={say} />, { ...services, onChange });
    expect(await screen.findByText("No phone yet.")).toBeTruthy();
    devices = [...devices, { ...device(1), name: "Pixel 9", kind: "app" }];
    act(() => changed({ kind: "device.signed_in" }));
    expect(await screen.findByText("Pixel 9")).toBeTruthy();
    expect(screen.queryByText("No phone yet.")).toBeNull();
  });

  it("drops a device that was signed out in another tab", async () => {
    let devices: object[] = [device(0, true), { ...device(1), name: "Pixel 9", kind: "app" }];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    let changed = (_: { kind: string }) => {};
    const onChange: typeof services.onChange = (f) => {
      changed = f as typeof changed;
      return () => {};
    };
    renderWith(<DevicesPanel say={say} />, { ...services, onChange });
    expect(await screen.findByText("Pixel 9")).toBeTruthy();
    devices = [device(0, true)];
    act(() => changed({ kind: "device.changed" }));
    expect(await screen.findByText("No phone yet.")).toBeTruthy();
  });

  it("says when no phone is signed in", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true)] } }) });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText("No phone yet.")).toBeTruthy();
  });

  it("says which device approved one by code", async () => {
    const devices = [device(0, true), { ...device(1), approved_by: "Browser 0" }];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText(/approved by code on Browser 0/)).toBeTruthy();
  });

  it("shows this device first and folds a long list behind Show N more", async () => {
    const devices = [...Array.from({ length: 9 }, (_, i) => device(i + 1)), device(0, true)];
    const { services } = makeServices({ "GET /api/v1/auth/devices": () => ({ body: { devices } }) });
    renderWith(<DevicesPanel say={say} />, services);
    const more = await screen.findByRole("button", { name: "Show 4 more" });
    const list = screen.getByRole("list", { name: "Browsers" });
    expect(list.querySelector(".set-ink")?.textContent).toBe("This browser");
    expect(within(list).getByText(/^Browser 0 · /)).toBeTruthy();
    fireEvent.click(more);
    expect(screen.getByText("Browser 9")).toBeTruthy();
  });

  it("asks before it signs out one device, and before everywhere else", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true), device(1)] } }),
      "DELETE /api/v1/auth/devices/d1": () => ({ body: {} }),
    });
    renderWith(<DevicesPanel say={say} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out Browser 1" }));
    const ask = screen.getByRole("dialog", { name: "Sign out Browser 1?" });
    fireEvent.click(within(ask).getByRole("button", { name: "Cancel" }));
    expect(f.of("DELETE", "/api/v1/auth/devices/d1")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Sign out Browser 1" }));
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(say).toHaveBeenCalledWith("Signed out Browser 1"));
    expect(f.of("DELETE", "/api/v1/auth/devices/d1")).toHaveLength(1);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "Sign out everywhere else" }));
    expect(screen.getByRole("dialog", { name: "Sign out everywhere else?" }).textContent).toContain(
      "Only this browser will stay signed in.",
    );
  });

  it("approves a new phone by the code it shows, after showing what asked", async () => {
    const found = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", where: "203.0.113.7", created_at: Date.now(), expires: 0 };
    const { services, f } = makeServices({
      "GET /api/v1/auth/devices": () => ({ body: { devices: [device(0, true)] } }),
      "POST /api/v1/trusted-devices/lookup": () => ({ body: found }),
      "POST /api/v1/trusted-devices/approve": () => ({ body: {} }),
    });
    renderWith(<DevicesPanel say={say} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    expect(screen.getByText('On the new device, choose "Use a code from a signed-in device".')).toBeTruthy();
    const approve = () => screen.queryByRole("button", { name: "Approve" });
    expect(approve()).toBeNull();
    fireEvent.change(screen.getByLabelText("Code on the new device"), { target: { value: " kq7-4xm " } });
    press(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("heading", { name: "Approve this device?" })).toBeTruthy();
    // The second click of a double click on Continue, which stood here.
    press(approve()!, 2);
    expect(approve()!.getAttribute("aria-busy")).not.toBe("true");
    expect(f.of("POST", "/api/v1/trusted-devices/approve")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/trusted-devices/lookup")[0]!.body).toEqual({ code: "kq7-4xm" });
    expect(screen.getByText(/It calls itself “Fold”/)).toBeTruthy();
    expect(screen.getByText("KQ7-4XM")).toBeTruthy();
    expect(screen.getByText("K Q 7, 4 X M")).toBeTruthy();
    expect(screen.getByText(/This server saw a phone ask .*, from 203\.0\.113\.7\./)).toBeTruthy();
    expect(screen.getByText(/Only approve a device you have in your hand/)).toBeTruthy();
    fireEvent.click(approve()!);
    await waitFor(() => expect(say).toHaveBeenCalledWith("Fold is signed in to your account"));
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
    renderWith(<DevicesPanel say={say} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    fireEvent.change(screen.getByLabelText("Code on the new device"), { target: { value: "AAA-AAA" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("No device is showing that code.")).toBeTruthy();
    known = true;
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(await screen.findByRole("button", { name: "Deny" }));
    await waitFor(() => expect(say).toHaveBeenCalledWith("Denied. Firefox on Linux can't sign in"));
    expect(f.of("POST", "/api/v1/trusted-devices/deny")[0]!.body).toEqual({ code: "KQ7-4XM" });
  });
});
