import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { Invites } from "./Invites.tsx";

const pending = { id: "iv_1", email: "bo@acme.dev", role: "member", invited_by: "Long", created_at: Date.now() - 60_000, expires_at: 0 };

function setup(emailed: boolean) {
  let invites = [pending];
  return makeServices({
    "GET /v1/invites": () => ({ body: { invites } }),
    "POST /v1/invites": (c) => {
      const b = c.body as { email: string; role: string };
      return { body: { ...pending, id: "iv_2", email: b.email, role: b.role, link: "https://cadenza.test/invite/cz_inv_x", emailed } };
    },
    "DELETE /v1/invites/iv_1": () => {
      invites = [];
      return { body: {} };
    },
  });
}

describe("Invites", () => {
  it("shows the link to send yourself when email is off", async () => {
    const { services, f } = setup(false);
    renderWith(<Invites />, services);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@acme.dev" } });
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "admin" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(await screen.findByText(/Email is off on this server: send this link yourself/)).toBeTruthy();
    expect(screen.getByText("https://cadenza.test/invite/cz_inv_x")).toBeTruthy();
    expect(f.of("POST", "/v1/invites")[0]?.body).toEqual({ email: "mai@acme.dev", role: "admin" });
  });

  it("says the invite was sent when email is on", async () => {
    const { services } = setup(true);
    renderWith(<Invites />, services);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@acme.dev" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(await screen.findByText("Invite sent to mai@acme.dev")).toBeTruthy();
  });

  it("lists pending invites and cancels one", async () => {
    const { services, f } = setup(true);
    renderWith(<Invites />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Cancel invite to bo@acme.dev" }));
    await screen.findByLabelText("Email");
    await new Promise((r) => setTimeout(r, 0));
    expect(f.of("DELETE", "/v1/invites/iv_1")).toHaveLength(1);
    expect(screen.queryByText("bo@acme.dev")).toBeNull();
  });
});
