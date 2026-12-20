import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const owner = { owner_id: "o_1", role: "owner", email: "long@acme.dev", name: "Long", mode: "public" };
const member = { ...owner, owner_id: "o_9", role: "member" };

function open(me: object, version: object, over: Routes = {}) {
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
  renderWith(<SettingsPage params={{}} />, services);
  return f;
}

const heading = (name: string) => screen.queryByRole("heading", { name });

describe("Settings shows only what applies", () => {
  it("separates what belongs to this browser from what belongs to this server", async () => {
    open(owner, { mode: "local" });
    expect(await screen.findByRole("heading", { name: "This browser" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: /^This server · / })).toBeTruthy();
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

  it("on a Public server: your sign-in, no device approval", async () => {
    open(member, { mode: "public", push: { web: true, apps: false } });
    expect(await screen.findByRole("heading", { name: "Clients: phones and browsers signed in" })).toBeTruthy();
    expect(heading("Phones and browsers")).toBeNull();
  });

  it("on a Local server: device approval, no sign-in sections", async () => {
    open({ ...owner, mode: "local" }, { mode: "local", push: true });
    expect(await screen.findByRole("heading", { name: "Phones and browsers" })).toBeTruthy();
    expect(heading("Your passkeys")).toBeNull();
    expect(heading("Clients: phones and browsers signed in")).toBeNull();
  });

  it("hides passkeys when they're off, and notifications when push isn't set up", async () => {
    open(member, { mode: "public", push: false, signin_methods: ["email"] });
    expect(await screen.findByRole("heading", { name: "Clients: phones and browsers signed in" })).toBeTruthy();
    expect(heading("Your passkeys")).toBeNull();
    expect(heading("Notifications")).toBeNull();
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
    open(member, { mode: "public", push: { web: true, apps: false } });
    expect(await screen.findByRole("heading", { name: "Notifications" })).toBeTruthy();
  });
});
