import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { InvitesSection } from "./InvitesSection.tsx";

const pending = {
  id: "iv_1",
  email: "bo@acme.dev",
  role: "admin",
  invited_by: "Long",
  created_at: Date.now() - 60_000,
  expires_at: Date.now(),
};

function setup(emailed: boolean) {
  let invites = [pending];
  return makeServices({
    "GET /api/v1/invites": () => ({ body: { invites } }),
    "POST /api/v1/invites": (c) => {
      const b = c.body as { email: string; role: string };
      invites = [{ ...pending, id: "iv_2", email: b.email, role: b.role }];
      return { body: { ...pending, id: "iv_2", email: b.email, role: b.role, link: "https://cadenza.test/invite/cz_inv_x", emailed } };
    },
    "DELETE /api/v1/invites/iv_1": () => {
      invites = [];
      return { body: {} };
    },
  });
}

const settings = { passkey: true, email_link: true, password: false, mail_ready: true };
const withSettings = (s: object) =>
  makeServices({
    "GET /api/v1/invites": () => ({ body: { invites: [] } }),
    "GET /api/v1/auth/settings": () => ({ body: { ...settings, ...s } }),
  }).services;

describe("Admin → Invites", () => {
  it("says which settings email needs, and where, instead of a form that can't work", async () => {
    renderWith(<InvitesSection owner />, withSettings({ mail_ready: false }));
    const lines = await screen.findByText(/CADENZA_SMTP_URL=/);
    expect(lines.textContent).toContain("CADENZA_SMTP_FROM='Cadenza <cadenza@example.com>'");
    expect(screen.getByText("~/.config/cadenza-server/env")).toBeTruthy();
    expect(screen.getByText("compose.override.yml")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  });

  it.each([
    ["Email code is off", { email_link: false }],
    ["only company SSO signs in", { sso: { on: true, only: true } }],
  ])("sends you to the sign-in methods when %s", async (_, s) => {
    renderWith(<InvitesSection owner />, withSettings(s));
    expect((await screen.findByRole("link", { name: "Sign-up and sign-in" })).getAttribute("href")).toBe("/admin/signin");
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  });

  it("shows a local error for an invalid email without sending", () => {
    const { services, f } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(f.of("POST", "/api/v1/invites")).toHaveLength(0);
    expect(screen.getByRole("alert").textContent).toMatch(/email address/);
  });

  it("explains that a copied link still needs email sign-in after a delivery failure", async () => {
    const { services, f } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@acme.dev" } });
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "admin" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect((await screen.findByText(/The invite email failed/)).textContent).toContain("Joining still requires a sign-in email");
    expect(f.of("POST", "/api/v1/invites")[0]?.body).toEqual({ email: "mai@acme.dev", role: "admin" });
  });

  it("keeps the replacement link available when delivery fails", async () => {
    const { services } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("https://cadenza.test/invite/cz_inv_x")).toBeTruthy();
  });

  it("revokes before resending: a failed replacement says the old link is gone, and leaves no two live links", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ body: {} }),
      "POST /api/v1/invites": () => ({ status: 409, body: { error: { kind: "conflict", message: "daily limit" } } }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/revoked, but a new one couldn't be made/);
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
  });

  it("makes no new invite when the old one was already accepted or revoked", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ status: 404, body: { error: { kind: "not_found", message: "no open invite" } } }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.of("POST", "/api/v1/invites")).toHaveLength(0);
  });

  it("offers an admin who isn't the owner neither the Admin role nor an admin's invite", async () => {
    const { services } = setup(true);
    renderWith(<InvitesSection />, services);
    expect(await screen.findByText("bo@acme.dev")).toBeTruthy();
    expect(screen.queryByLabelText("Role")).toBeNull();
    expect(screen.queryByRole("button", { name: "Resend the invite to bo@acme.dev" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Revoke the invite to bo@acme.dev" })).toBeNull();
  });

  it("revokes a pending invite", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Revoke the invite to bo@acme.dev" }));
    expect(await screen.findByText("Revoked the invite to bo@acme.dev")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
    await waitFor(() => expect(screen.getByText(/No pending invites/)).toBeTruthy());
  });

  it("resends as a fresh invite with the same address and role", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("Sent a new invite to bo@acme.dev")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
    expect(f.of("POST", "/api/v1/invites")[0]?.body).toEqual({ email: "bo@acme.dev", role: "admin" });
  });
});
