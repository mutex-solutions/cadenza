import { act, fireEvent, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { updateCheckToldPref } from "../../app/prefs.ts";
import { LibraryMenu } from "./LibraryMenu.tsx";

const more = () => screen.getByRole("button", { name: /more/i });
const menu = (role: string, check: object = { state: "on", new_version: "0.4.1" }) => {
  const { services, f } = makeServices({
    "GET /api/v1/me": () => ({ body: { owner_id: "o", role } }),
    "GET /api/v1/admin/update-check": () => ({ body: check }),
  });
  renderWith(<LibraryMenu />, services);
  fireEvent.click(more());
  return f;
};

describe("LibraryMenu → Admin", () => {
  beforeEach(() => updateCheckToldPref.set(false));

  it.each([
    ["Update check begins soon", { state: "on", first_at: 1 }],
    ["Update check: yes or no?", { state: "ask" }],
  ])("says once: %s", async (hint, check) => {
    menu("owner", check);
    expect(await screen.findByText(hint)).toBeTruthy();
    fireEvent.click(more());
    fireEvent.click(more());
    expect(await screen.findByRole("menuitem", { name: /Admin/ })).toBeTruthy();
    expect(screen.queryByText(hint)).toBeNull();
  });

  it("leads from the notice to the switch", async () => {
    menu("owner", { state: "on", first_at: 1 });
    fireEvent.click(await screen.findByText("Update check begins soon"));
    expect(location.pathname).toBe("/admin/server");
  });

  it.each([{ state: "off" }, { state: "on", last_at: 5 }])("says nothing of a check that is off or has begun: %o", async (check) => {
    menu("owner", check);
    expect(await screen.findByRole("menuitem", { name: /Admin/ })).toBeTruthy();
    expect(screen.queryByText(/update check/i)).toBeNull();
  });

  it("tells the owner about a newer version", async () => {
    menu("owner");
    expect(await screen.findByText("Version 0.4.1 is out")).toBeTruthy();
  });

  it("asks again each time it opens", async () => {
    const check: Record<string, unknown> = { state: "on", last_at: 5 };
    menu("owner", check);
    await screen.findByRole("menuitem", { name: /Admin/ });
    expect(screen.queryByText(/is out/)).toBeNull();
    check.new_version = "0.4.1";
    fireEvent.click(more());
    fireEvent.click(more());
    expect(await screen.findByText("Version 0.4.1 is out")).toBeTruthy();
  });

  it("does not check for updates while the menu is closed", async () => {
    const f = menu("owner");
    await screen.findByText("Version 0.4.1 is out");
    fireEvent.click(more());
    window.dispatchEvent(new Event("focus"));
    await Promise.resolve();
    expect(f.of("GET", "/api/v1/admin/update-check")).toHaveLength(1);
  });

  it.each(["offline", "pending"])("reopens after the first role read is %s", async (first) => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let reads = 0;
    const { services } = makeServices({
      "GET /api/v1/me": async () => {
        if (++reads === 1) {
          if (first === "offline") throw new TypeError("offline");
          await held;
        }
        return { body: { owner_id: "o", role: "owner" } };
      },
      "GET /api/v1/admin/update-check": () => ({ body: { state: "off" } }),
    });
    renderWith(<LibraryMenu />, services);
    fireEvent.click(more());
    const popup = await screen.findByRole("menu");
    expect(reads).toBe(1);
    fireEvent.keyDown(popup, { key: "Escape" });
    fireEvent.click(more());
    await act(async () => release());
    expect(reads).toBe(first === "offline" ? 2 : 1);
    expect(screen.getByRole("menuitem", { name: /Admin/ })).toBeTruthy();
  });

  it("asks and tells members nothing", async () => {
    const f = menu("member");
    await screen.findByRole("menuitem", { name: /Archived/ });
    expect(screen.queryByText(/is out/)).toBeNull();
    expect(f.of("GET", "/api/v1/admin/update-check")).toHaveLength(0);
  });
});
