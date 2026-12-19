import { screen } from "@testing-library/react";
import type { Me } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AccountData, AdminSettings, ServerSettings } from "./AccountSettings.tsx";
import { meOwner } from "./fixtures.ts";

const routes = {
  "GET /v1/server/mode": () => ({ body: { mode: "public", locked: false, public_url: "https://cadenza.example.com", email: true } }),
  "GET /v1/accounts": () => ({ body: { accounts: [] } }),
  "GET /v1/invites": () => ({ body: { invites: [] } }),
  "GET /v1/admin/reports": () => ({ body: { reports: [] } }),
  "GET /v1/reports": () => ({ body: { reports: [] } }),
};

function all(me: Me) {
  return (
    <>
      <ServerSettings me={me} onChange={() => {}} />
      <AdminSettings me={me} />
      <AccountData me={me} />
    </>
  );
}

describe("account settings", () => {
  it("shows admins the mode, invites, accounts and reports, in the mock's order", async () => {
    const { services } = makeServices(routes);
    renderWith(all(meOwner), services);
    expect(await screen.findByRole("heading", { name: "Server mode" })).toBeTruthy();
    const names = screen.getAllByRole("heading").map((h) => h.textContent);
    expect(names).toEqual(["Server mode", "Invites", "Accounts", "Reports", "Content reports"]);
    expect(screen.getByRole("radio", { name: "Public" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("https://cadenza.example.com")).toBeTruthy();
    expect(screen.getByRole("link", { name: /Export everything/ })).toBeTruthy();
  });

  it("shows members only the mode and their data", async () => {
    const { services } = makeServices(routes);
    renderWith(all({ ...meOwner, owner_id: "o_9", role: "member" } as Me), services);
    expect(await screen.findByRole("heading", { name: "Server mode" })).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("heading", { name: "Accounts" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Invites" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Content reports" })).toBeNull();
    expect(screen.getByRole("link", { name: /Export everything/ })).toBeTruthy();
  });
});
