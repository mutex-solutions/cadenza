import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import AdminPage from "./AdminPage.tsx";
import { meOwner } from "./fixtures.ts";

const routes = (me: object) => ({
  "GET /v1/me": () => ({ body: me }),
  "GET /v1/server/mode": () => ({ body: { mode: "public", locked: true, public_url: "https://cadenza.example.com", email: true } }),
  "GET /v1/accounts": () => ({ body: { accounts: [] } }),
  "GET /v1/invites": () => ({ body: { invites: [] } }),
  "GET /v1/admin/reports": () => ({ body: { reports: [] } }),
  "GET /v1/reports": () => ({ body: { reports: [] } }),
  "GET /v1/auth/settings": () => ({ status: 404, body: { error: { kind: "not_found", message: "no" } } }),
});

describe("/admin", () => {
  it("shows admins the server, invites, accounts and reports", async () => {
    const { services } = makeServices(routes(meOwner));
    renderWith(<AdminPage />, services);
    expect(await screen.findByRole("heading", { name: "Admin" })).toBeTruthy();
    expect(await screen.findByRole("heading", { name: "Server mode" })).toBeTruthy();
    expect(screen.getByText(/set by CADENZA_MODE/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Accounts" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Invites" })).toBeTruthy();
  });

  it("is not found for members", async () => {
    const { services } = makeServices(routes({ ...meOwner, owner_id: "o_9", role: "member" }));
    renderWith(<AdminPage />, services);
    expect(await screen.findByText(/admin/)).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Accounts" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Admin" })).toBeNull();
  });
});
