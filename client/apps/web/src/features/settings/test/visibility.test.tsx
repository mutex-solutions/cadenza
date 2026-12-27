import { usageAtWarning } from "@cadenza/app-state/test/library";
import { act, fireEvent, screen, within } from "@testing-library/react";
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

const home = { owner_password: true, owner_password_only: true, password: false, passkey: true };
const homeName = "Password on the home network";

it("asks for the owner's password before opening home sign-in", async () => {
  let body: unknown;
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, home_password: !!body } }),
      "POST /api/v1/auth/settings/change": (c) => {
        body = c.body;
        return { body: { ...home, home_password: true } };
      },
    },
  );
  await screen.findByText("Home · localhost:3000 · Local mode");
  await screen.findByText(homeName);
  expect(screen.getByText(/Without HTTPS/)).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: homeName }));
  expect(body).toBeUndefined();
  expect(document.activeElement).toBe(screen.getByLabelText("Current password"));
  expect(within(screen.getByRole("form", { name: homeName })).getByText(/internet.*tunnel or proxy.*Without HTTPS/)).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Current password"), { target: { value: "test" } });
  fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
  const saved = await screen.findByRole("switch", { name: homeName, checked: true });
  expect(document.activeElement).toBe(saved);
  expect(body).toEqual({ home_password: true, current_password: "test" });
});

it("cancelling home sign-in confirmation clears the previous error", async () => {
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, home_password: false } }),
      "POST /api/v1/auth/settings/change": () => ({ status: 400, body: { error: { kind: "invalid", message: "wrong password" } } }),
    },
  );
  const toggle = await screen.findByRole("switch", { name: homeName });
  fireEvent.click(toggle);
  fireEvent.change(screen.getByLabelText("Current password"), { target: { value: "test" } });
  fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
  await screen.findByText(/wrong password/i);
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  fireEvent.click(toggle);
  expect(screen.getByLabelText<HTMLInputElement>("Current password").value).toBe("");
  expect(screen.queryByText(/wrong password/i)).toBeNull();
});

it("returning to Server shows home sign-in enabled in another tab", async () => {
  let enabled = false;
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, home_password: enabled } }),
    },
  );
  await screen.findByRole("switch", { name: homeName, checked: false });
  fireEvent.blur(window);
  enabled = true;
  await act(async () => {
    fireEvent.focus(window);
  });
  expect(screen.getByRole("switch", { name: homeName }).getAttribute("aria-checked")).toBe("true");
});

it("explains why a saved home preference cannot enable password sign-in after a passkey", async () => {
  let enabled = true;
  const settings = () => ({ body: { ...home, owner_password_only: false, home_password: enabled } });
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": settings,
      "POST /api/v1/auth/settings/change": () => {
        enabled = false;
        return settings();
      },
    },
  );
  const toggle = await screen.findByRole("switch", { name: homeName, checked: true });
  expect(screen.getByText(/does nothing right now.*Approve new devices with a code/i)).toBeTruthy();
  expect(screen.queryByText(/Without HTTPS/)).toBeNull();
  fireEvent.click(toggle);
  expect(screen.queryByText(/Without HTTPS/)).toBeNull();
  fireEvent.change(screen.getByLabelText("Current password"), { target: { value: "test" } });
  fireEvent.click(screen.getByRole("button", { name: "Turn off" }));
  const off = await screen.findByRole<HTMLButtonElement>("switch", { name: homeName, checked: false });
  expect(off.disabled).toBe(true);
});

it("keeps the latest home choice when a previous refresh finishes late", async () => {
  const earlier = Promise.withResolvers<void>();
  let reads = 0;
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": async () => {
        const read = ++reads;
        if (read === 2) await earlier.promise;
        return { body: { ...home, home_password: read === 3 } };
      },
    },
  );
  await screen.findByRole("switch", { name: homeName, checked: false });
  await act(async () => {
    fireEvent.focus(window);
    fireEvent.focus(window);
  });
  expect(reads).toBe(3);
  await act(async () => earlier.resolve());
  expect(screen.getByRole("switch", { name: homeName, checked: true })).toBeTruthy();
});

it("does not reverse an open confirmation and refreshes on cancel", async () => {
  let enabled = false;
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, home_password: enabled } }),
    },
  );
  fireEvent.click(await screen.findByRole("switch", { name: homeName, checked: false }));
  enabled = true;
  await act(async () => {
    fireEvent.focus(window);
  });
  expect(screen.getByRole("button", { name: "Turn on" })).toBeTruthy();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  });
  expect(screen.getByRole("switch", { name: homeName }).getAttribute("aria-checked")).toBe("true");
});

it("explains when the home password needs a passkey too", async () => {
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, owner_password_only: false, password: true, home_password: false } }),
    },
  );
  const toggle = await screen.findByRole<HTMLButtonElement>("switch", { name: homeName });
  expect(toggle.disabled).toBe(false);
  expect(screen.getByText(/also need a passkey/i)).toBeTruthy();
});

it("keeps Data usable but waits to place Admin until an older server answers without a switch", async () => {
  const reply = Promise.withResolvers<void>();
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": async () => {
        await reply.promise;
        return { body: home };
      },
    },
  );
  await screen.findByRole("link", { name: "Export everything" });
  expect(heading("Admin")).toBeNull();
  await act(async () => reply.resolve());
  expect(heading("Admin")).toBeTruthy();
  expect(heading("Security")).toBeNull();
});

it("shows a failed Security read and recovers when the owner returns", async () => {
  let offline = true;
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () =>
        offline
          ? { status: 500, body: { error: { kind: "internal", message: "Cannot read sign-in settings" } } }
          : { body: { ...home, home_password: false } },
    },
  );
  const security = await screen.findByRole("region", { name: "Security" });
  expect(await within(security).findByRole("alert")).toBeTruthy();
  expect(heading("Admin")).toBeTruthy();
  offline = false;
  fireEvent.focus(window);
  await within(security).findByRole("switch", { name: homeName });
  expect(within(security).queryByRole("alert")).toBeNull();

  offline = true;
  fireEvent.focus(window);
  await within(security).findByRole("alert");
  expect(within(security).getByRole<HTMLButtonElement>("switch").disabled).toBe(true);
  offline = false;
  await act(async () => {
    fireEvent.click(within(security).getByRole("button", { name: "Try again" }));
  });
  expect(within(security).queryByRole("alert")).toBeNull();
  expect(within(security).getByRole<HTMLButtonElement>("switch").disabled).toBe(false);
});

it("gives the address requirement instead of turn-on instructions when blocked", async () => {
  open(
    owner,
    { mode: "local" },
    {
      "GET /api/v1/auth/settings": () => ({ body: { ...home, home_password: false, home_password_blocked: true } }),
    },
  );
  await screen.findByText(/private IP/);
  expect(screen.queryByText(/Without HTTPS/)).toBeNull();
});

it.each([
  { mode: "public", role: "member" },
  { mode: "public", role: "admin" },
  { mode: "local", role: "owner" },
])("shows applicable usage for a $mode $role", async ({ mode, role }) => {
  open(
    { ...member, mode, role },
    { mode },
    {
      "GET /api/v1/account/usage": () => ({
        body: usageAtWarning,
      }),
    },
  );
  expect(await screen.findByText("8,000 of 10,000")).toBeTruthy();
  expect(await screen.findByText(/No limit/)).toBeTruthy();
  expect(screen.getAllByRole("meter")).toHaveLength(1);
  expect(screen.getByText(/77 live connections/)).toBeTruthy();
  if (mode === "public") expect(await screen.findByText(/Share by email/)).toBeTruthy();
  else expect(screen.queryByText(/Share by email|Send a copy|Send again|others’ artifacts/)).toBeNull();
  if (role === "admin") expect(await screen.findByText(/Invite people to join/)).toBeTruthy();
  else expect(screen.queryByText(/Invite people to join/)).toBeNull();
  expect(screen.getByText(/80%/)).toBeTruthy();
});
