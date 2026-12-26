import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const owner = { owner_id: "o_1", role: "owner", email: "long@acme.dev", name: "Long", mode: "public" };
const member = { ...owner, owner_id: "o_9", role: "member" };

function open(me: object, version: object, over: Routes = {}, section = "server") {
  const { services, f } = makeServices(
    settingsRoutes({
      "GET /api/v1/me": () => ({ body: me }),
      "GET /api/v1/version": () => ({
        body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, ...version },
      }),
      "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
      "GET /api/v1/auth/devices": () => ({ body: { devices: [] } }),
      ...over,
    }),
  );
  renderWith(<SettingsPage params={{ "*": section }} />, services);
  return f;
}

const heading = (name: string) => screen.queryByRole("heading", { name });
const railLink = (name: string) =>
  within(screen.getByRole("navigation", { name: "Settings sections" })).queryByRole("link", { name: new RegExp(`^${name}`) });

describe("Settings shows only what applies", () => {
  it("separates what belongs to this browser from what belongs to this source", async () => {
    open(owner, { mode: "local" });
    expect(await screen.findByRole("heading", { name: "This browser" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Home" })).toBeTruthy();
    expect(await screen.findByText("Home · localhost:3000 · Local mode")).toBeTruthy();
    expect(railLink("Server")).toBeTruthy();
    expect(railLink("People")).toBeNull();
  });

  it("in Public mode lists People and names the last section Account", async () => {
    open(member, { mode: "public", push: false });
    expect(await screen.findByText("Home · localhost:3000 · Public mode")).toBeTruthy();
    expect(railLink("People")).toBeTruthy();
    expect(railLink("Account")).toBeTruthy();
    expect(railLink("Server")).toBeNull();
  });

  it("never shows the server's own settings, and links admins to /admin", async () => {
    open(owner, { mode: "public", push: true, signin_methods: ["passkey", "email"] });
    expect(await screen.findByRole("link", { name: /Server admin/ })).toBeTruthy();
    expect(screen.getByRole("link", { name: /Server admin/ }).getAttribute("href")).toBe("/admin");
    for (const h of ["Server mode", "Accounts", "Users", "Invites", "Content reports", "Reports", "Sign-in"]) expect(heading(h)).toBeNull();
  });

  it("gives members no admin link", async () => {
    open(member, { mode: "public", push: { web: true, apps: false } });
    expect(await screen.findByRole("heading", { name: "Your passkeys" })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /Server admin/ })).toBeNull();
    expect(heading("Admin")).toBeNull();
  });

  it("on a Public server: your sign-in under Account, and what is signed in under Clients", async () => {
    open(member, { mode: "public", push: { web: true, apps: false } });
    expect(await screen.findByRole("button", { name: /Security log/ })).toBeTruthy();
    expect(heading("Browsers")).toBeNull();
  });

  it("on a Public server: Clients lists phones and browsers with CLIs", async () => {
    open(member, { mode: "public", push: false }, { "GET /api/v1/auth/devices": () => ({ body: { devices: [] } }) }, "clients");
    expect(await screen.findByRole("heading", { name: "Browsers" })).toBeTruthy();
    expect(await screen.findByRole("heading", { name: "Phones" })).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Approve a phone or browser" })).toBeTruthy();
    expect(screen.queryByText(/^Local mode has no accounts/)).toBeNull();
  });

  it("on a Local server: device approval, no sign-in sections", async () => {
    open({ ...owner, mode: "local" }, { mode: "local", push: true }, {}, "clients");
    expect(await screen.findByRole("heading", { name: "Browsers" })).toBeTruthy();
    expect(heading("Your passkeys")).toBeNull();
    expect(screen.queryByRole("button", { name: /Security log/ })).toBeNull();
    expect(screen.getByText(/^Local mode has no accounts/)).toBeTruthy();
  });

  it("hides passkeys when they're off, and notifications when push isn't set up", async () => {
    open(member, { mode: "public", push: false, signin_methods: ["email"] });
    expect(await screen.findByRole("button", { name: /Security log/ })).toBeTruthy();
    expect(heading("Your passkeys")).toBeNull();
    expect(railLink("Notifications")).toBeNull();
  });

  it("with passkeys off, keeps the passkeys you have removable and their recovery codes renewable", async () => {
    const f = open(
      owner,
      { mode: "public", push: false, signin_methods: ["sso"] },
      {
        "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [{ id: "pk1", name: "Laptop", synced: true, created_at: Date.now() }] } }),
      },
    );
    expect(await screen.findByRole("button", { name: "Remove Laptop" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /New recovery codes/ })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Add a passkey/ })).toBeNull();
    expect(f.of("GET", "/api/v1/auth/passkeys")).toHaveLength(1);
  });

  it("loads your passkeys from the real endpoint when they're on", async () => {
    const f = open(member, { mode: "public", push: false, signin_methods: ["passkey"] });
    expect(await screen.findByRole("button", { name: /Add a passkey/ })).toBeTruthy();
    expect(f.of("GET", "/api/v1/auth/passkeys")).toHaveLength(1);
  });

  it("shows notifications when push is set up", async () => {
    open(member, { mode: "public", push: { web: true, apps: false } }, {}, "notifications");
    expect(await screen.findByRole("heading", { name: "Notifications", level: 1 })).toBeTruthy();
    expect(railLink("Notifications")?.getAttribute("aria-current")).toBe("page");
  });
});
