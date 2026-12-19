import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AccountSettings } from "./AccountSettings.tsx";
import { meOwner } from "./fixtures.ts";

const routes = (me: object) => ({
  "GET /v1/me": () => ({ body: me }),
  "GET /v1/server/mode": () => ({ body: { mode: "public", locked: false, public_url: "", email: true } }),
  "GET /v1/accounts": () => ({ body: { accounts: [] } }),
  "GET /v1/invites": () => ({ body: { invites: [] } }),
  "GET /v1/admin/reports": () => ({ body: { reports: [] } }),
  "GET /v1/reports": () => ({ body: { reports: [] } }),
});

describe("AccountSettings", () => {
  it("shows admins the accounts, invites and reports", async () => {
    const { services } = makeServices(routes(meOwner));
    renderWith(<AccountSettings />, services);
    expect(await screen.findByRole("heading", { name: "Accounts" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Invites" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Reports" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Content reports" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Data" })).toBeTruthy();
  });

  it("shows members only the mode and their data", async () => {
    const { services } = makeServices(routes({ ...meOwner, owner_id: "o_9", role: "member" }));
    renderWith(<AccountSettings />, services);
    expect(await screen.findByRole("heading", { name: "Data" })).toBeTruthy();
    expect(await screen.findByRole("heading", { name: "Server mode" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Accounts" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Invites" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Content reports" })).toBeNull();
  });
});
