import { screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import AdminPage from "./AdminPage.tsx";
import { meOwner } from "./fixtures.ts";

const current = { server: "0.2.7", mode: "public", signup: "invite", signin_methods: ["passkey", "email"] };
const routes = (me: object, version: object) => ({
  "GET /api/v1/me": () => ({ body: me }),
  "GET /api/v1/version": () => ({ body: version }),
  "GET /api/v1/server/mode": () => ({ body: { mode: "public", locked: true, public_url: "https://cadenza.example.com", email: true } }),
  "GET /api/v1/auth/log": () => ({ body: { entries: [{ id: "1", at: Date.now(), kind: "signin", method: "passkey" }] } }),
  "GET /api/v1/accounts": () => ({ body: { accounts: [] } }),
  "GET /api/v1/invites": () => ({ body: { invites: [] } }),
  "GET /api/v1/admin/reports": () => ({ body: { reports: [] } }),
  "GET /api/v1/admin/log": () => ({
    body: {
      items: [
        { at: Date.now(), actor: "Alex", action: "invite-link", target: "il_testabcdefgh", detail: "member" },
        { at: Date.now(), actor: "Alex", action: "invite-link-end", target: "il_testabcdefgh" },
        { at: Date.now(), actor: "Long", action: "role", target: "Mai Tran", detail: "admin" },
      ],
    },
  }),
  "GET /api/v1/reports": () => ({ body: { reports: [] } }),
  "GET /api/v1/auth/settings": () => ({ status: 404, body: { error: { kind: "not_found", message: "no" } } }),
});

/** Makes the window wide (the menu beside the section) or phone-sized. */
function screenWidth(wide: boolean) {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: q.includes("max-width") ? !wide : wide,
    media: q,
    addEventListener() {},
    removeEventListener() {},
  }));
}

function open(path: string, me: object = meOwner, version: object = current) {
  const { services, f } = makeServices(routes(me, version));
  renderWith(<AdminPage params={{ "*": path }} />, services);
  return f;
}

const member = { ...meOwner, owner_id: "o_9", role: "member" };

afterEach(() => vi.unstubAllGlobals());

describe("/admin", () => {
  it("is not found for members, on every section", async () => {
    screenWidth(true);
    open("", member);
    expect(await screen.findByText("There's no page at /admin.")).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "Admin sections" })).toBeNull();
  });

  it("is not found for members on a section's address too", async () => {
    screenWidth(true);
    const f = open("users", member);
    expect(await screen.findByText("There's no page at /admin/users.")).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Users" })).toBeNull();
    expect(f.of("GET", "/api/v1/accounts")).toHaveLength(0);
  });

  it("is not found for a section that doesn't exist", async () => {
    screenWidth(true);
    open("nope");
    expect(await screen.findByRole("heading", { level: 1, name: "There's no page at /admin/nope." })).toBeTruthy();
  });

  it("shows the section menu beside Users on a wide window", async () => {
    screenWidth(true);
    open("");
    const nav = await screen.findByRole("navigation", { name: "Admin sections" });
    expect(within(nav).getAllByRole("link")).toHaveLength(6);
    expect(
      within(nav)
        .getByRole("link", { name: /^Users/ })
        .getAttribute("aria-current"),
    ).toBe("page");
    expect(screen.getByRole("heading", { level: 1, name: "Users" })).toBeTruthy();
  });

  it("is the menu alone on a phone, and a section is its own page with ‹ Admin", async () => {
    screenWidth(false);
    open("");
    expect(await screen.findByRole("navigation", { name: "Admin sections" })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 1, name: "Users" })).toBeNull();
  });

  it("opens one section on a phone with a way back to the menu", async () => {
    screenWidth(false);
    open("server");
    expect(await screen.findByRole("heading", { level: 1, name: "Server" })).toBeTruthy();
    expect(screen.getByRole("link", { name: /Admin/ }).getAttribute("href")).toBe("/admin");
    expect(screen.queryByRole("navigation", { name: "Admin sections" })).toBeNull();
  });

  it("leaves out Invites in Local mode, and keeps Sign-up and sign-in to set up ahead of Public", async () => {
    screenWidth(true);
    open("", { ...meOwner, mode: "local" });
    const nav = await screen.findByRole("navigation", { name: "Admin sections" });
    expect(within(nav).queryByRole("link", { name: /^Invites/ })).toBeNull();
    expect(within(nav).getByRole("link", { name: /^Sign-up and sign-in/ })).toBeTruthy();
    expect(within(nav).getByRole("link", { name: /^Server/ })).toBeTruthy();
  });

  it("says in Local mode where other people are added, not that they join from an invite", async () => {
    screenWidth(true);
    open("signin", { ...meOwner, mode: "local" }, { ...current, mode: "local" });
    expect(await screen.findByText("Only you")).toBeTruthy();
    expect(screen.queryByText(/Invite only/)).toBeNull();
    expect(
      screen
        .getByText(/To add other people/)
        .querySelector("a")
        ?.getAttribute("href"),
    ).toBe("/admin/server");
  });

  it("says Only you beside Sign-up on the Server page in Local mode", async () => {
    screenWidth(true);
    open("server", { ...meOwner, mode: "local" }, { ...current, mode: "local" });
    expect(await screen.findByText("Only you")).toBeTruthy();
    expect(screen.queryByText("Invite only")).toBeNull();
  });

  it("shows admins the locked mode, version and sign-up policy", async () => {
    screenWidth(true);
    open("server", { ...meOwner, role: "admin" });
    expect(await screen.findByText(/Set by CADENZA_MODE/)).toBeTruthy();
    expect(await screen.findByText("Invite only")).toBeTruthy();
    expect(screen.getByText("0.2.7")).toBeTruthy();
  });

  it("shows only available server details on older versions", async () => {
    const f = open("server", meOwner, { server: "0.2.6", mode: "public" });
    expect(await screen.findByText("0.2.6")).toBeTruthy();
    expect(screen.queryByText("Sign-up")).toBeNull();
    expect(f.of("GET", "/api/v1/admin/status")).toHaveLength(0);
  });

  it("opens both report queues", async () => {
    open("reports");
    expect(await screen.findByText("None to decide")).toBeTruthy();
    expect(await screen.findByText("None open")).toBeTruthy();
  });

  it("shows the server-wide security log", async () => {
    screenWidth(true);
    open("log");
    expect(await screen.findByText("Changed a role")).toBeTruthy();
    expect(screen.getByText("Created an invite link")).toBeTruthy();
    expect(screen.getByText("Ended an invite link")).toBeTruthy();
    expect(screen.queryAllByText("Alex → Link abcdefgh")).toHaveLength(2);
    expect(await screen.findByText("Signed in with a passkey")).toBeTruthy();
    expect(screen.getByText("Long → Mai Tran · admin")).toBeTruthy();
  });

  it("shows the sign-up mode read-only and the allowed methods", async () => {
    screenWidth(true);
    open("signin");
    expect(await screen.findByText(/Invite only/)).toBeTruthy();
    expect(screen.getByText("Passkeys, Email code")).toBeTruthy();
  });
});
