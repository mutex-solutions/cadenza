import { act, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import LibraryPage from "../library/LibraryPage.tsx";
import { DeviceWaits } from "./DeviceWaits.tsx";

const phone = { id: "d1", name: "Pixel 9", code: "482 193", kind: "phone", requested_at: 0 };

function open(mode: string, first: object[] = []) {
  let requests = first;
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode } }),
    "GET /api/v1/trusted-devices/requests": () => ({ body: { requests } }),
  });
  renderWith(<DeviceWaits />, services);
  return { asked: () => f.of("GET", "/api/v1/trusted-devices/requests").length, now: (r: object[]) => (requests = r), f };
}

describe("a device that waits for approval", () => {
  it("is named over the library, with the way to approve it", async () => {
    open("local", [phone]);
    expect((await screen.findByRole("status")).textContent).toContain("Pixel 9 is waiting for your approval.");
    expect(screen.getByRole("link").getAttribute("href")).toBe("/settings/clients");
  });

  it("shows when you come back to the library after pressing Connect elsewhere, and goes once answered", async () => {
    const t = open("local");
    await waitFor(() => expect(t.asked()).toBe(1));
    expect(screen.queryByRole("status")).toBeNull();
    t.now([phone, { ...phone, id: "d2" }]);
    act(() => void window.dispatchEvent(new Event("focus")));
    expect((await screen.findByRole("status")).textContent).toContain("2 devices are waiting for your approval.");
    expect(screen.getByRole("link").textContent).toBe("Open Settings → Devices");
    t.now([]);
    act(() => void window.dispatchEvent(new Event("focus")));
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  it("stays when an earlier question is answered, or fails, after a later one", async () => {
    const answers: { found: (r: object) => void; failed: (e: Error) => void }[] = [];
    const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { mode: "local" } }) });
    const call = services.client.call.bind(services.client);
    services.client.call = ((name: string, ...rest: []) =>
      name === "trusted-device-requests"
        ? new Promise((found, failed) => answers.push({ found, failed }))
        : (call as (...a: unknown[]) => unknown)(name, ...rest)) as typeof services.client.call;
    renderWith(<DeviceWaits />, services);
    for (const asked of [1, 2, 3]) {
      await waitFor(() => expect(answers).toHaveLength(asked));
      if (asked < 3) act(() => void window.dispatchEvent(new Event("focus")));
    }
    await act(async () => answers[2]!.found({ requests: [phone] }));
    expect(screen.getByRole("status").textContent).toContain("Pixel 9 is waiting");
    await act(async () => answers[0]!.found({ requests: [] }));
    await act(async () => answers[1]!.failed(new Error("offline")));
    expect(screen.getByRole("status").textContent).toContain("Pixel 9 is waiting");
  });

  it("is asked for when you come back, after the server did not answer at first", async () => {
    let up = false;
    const { services, f } = makeServices({
      "GET /api/v1/version": () => (up ? { body: { mode: "local" } } : { status: 503, body: {} }),
      "GET /api/v1/trusted-devices/requests": () => ({ body: { requests: [phone] } }),
    });
    renderWith(<DeviceWaits />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/version")).toHaveLength(1));
    await act(async () => undefined);
    up = true;
    act(() => void window.dispatchEvent(new Event("focus")));
    expect(await screen.findByText("Pixel 9 is waiting for your approval.")).toBeTruthy();
  });

  it("is not asked for on a Public server", async () => {
    const t = open("public", [phone]);
    await waitFor(() => expect(t.f.of("GET", "/api/v1/version")).toHaveLength(1));
    act(() => void window.dispatchEvent(new Event("focus")));
    expect(t.asked()).toBe(0);
  });

  it("shows on the library page itself", async () => {
    const { services } = makeServices({
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/version": () => ({ body: { mode: "local" } }),
      "GET /api/v1/trusted-devices/requests": () => ({ body: { requests: [phone] } }),
    });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByText("Pixel 9 is waiting for your approval.")).toBeTruthy();
  });
});
