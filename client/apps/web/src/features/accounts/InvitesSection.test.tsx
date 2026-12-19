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
    "GET /v1/invites": () => ({ body: { invites } }),
    "POST /v1/invites": (c) => {
      const b = c.body as { email: string; role: string };
      invites = [{ ...pending, id: "iv_2", email: b.email, role: b.role }];
      return { body: { ...pending, id: "iv_2", email: b.email, role: b.role, link: "https://cadenza.test/invite/cz_inv_x", emailed } };
    },
    "DELETE /v1/invites/iv_1": () => {
      invites = [];
      return { body: {} };
    },
  });
}

describe("Admin → Invites", () => {
  it("shows the link to send yourself when email is off", async () => {
    const { services, f } = setup(false);
    renderWith(<InvitesSection />, services);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@acme.dev" } });
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "admin" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(await screen.findByText(/Email is off on this server: send this link yourself/)).toBeTruthy();
    expect(f.of("POST", "/v1/invites")[0]?.body).toEqual({ email: "mai@acme.dev", role: "admin" });
  });

  it("keeps the replacement link available when email is off", async () => {
    const { services } = setup(false);
    renderWith(<InvitesSection />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("https://cadenza.test/invite/cz_inv_x")).toBeTruthy();
  });

  it("keeps the original invite when a resend fails", async () => {
    const { services, f } = makeServices({
      "GET /v1/invites": () => ({ body: { invites: [pending] } }),
      "POST /v1/invites": () => ({ status: 409, body: { error: { kind: "conflict", message: "daily limit" } } }),
    });
    renderWith(<InvitesSection />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.of("DELETE", "/v1/invites/iv_1")).toHaveLength(0);
  });

  it("revokes a pending invite", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Revoke the invite to bo@acme.dev" }));
    expect(await screen.findByText("Revoked the invite to bo@acme.dev")).toBeTruthy();
    expect(f.of("DELETE", "/v1/invites/iv_1")).toHaveLength(1);
    await waitFor(() => expect(screen.getByText(/No pending invites/)).toBeTruthy());
  });

  it("resends as a fresh invite with the same address and role", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("Sent a new invite to bo@acme.dev")).toBeTruthy();
    expect(f.of("DELETE", "/v1/invites/iv_1")).toHaveLength(1);
    expect(f.of("POST", "/v1/invites")[0]?.body).toEqual({ email: "bo@acme.dev", role: "admin" });
  });
});
