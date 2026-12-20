import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { account, meOwner } from "./fixtures.ts";
import { UserSheet } from "./UserSheet.tsx";

const stale = {
  status: 403,
  body: {
    error: {
      kind: "forbidden",
      message: "this needs a sign-in from the last 10 minutes",
      fix: "sign in again (passkey or emailed code), then try straight away",
    },
  },
};

describe("Admin → delete an account with an old sign-in", () => {
  it("offers to sign in again and comes back to /admin/users", async () => {
    const go = vi.fn();
    const { services, f } = makeServices({
      "POST /api/v1/accounts/o_3/remove": () => stale,
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    renderWith(
      <UserSheet me={meOwner} user={account("o_3", "Alex Le", "member")} onClose={() => {}} onChanged={() => {}} go={go} />,
      services,
    );
    fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
    const confirm = screen.getByRole("dialog", { name: "Delete Alex Le?" });
    fireEvent.change(within(confirm).getByLabelText(/to confirm/), { target: { value: "o_3@acme.dev" } });
    fireEvent.click(within(confirm).getByRole("button", { name: "Delete account" }));
    fireEvent.click(await within(confirm).findByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fadmin%2Fusers"));
    expect(f.of("POST", "/api/v1/accounts/o_3/remove")).toHaveLength(1);
  });

  it("offers no sign-in for other refusals", async () => {
    const { services } = makeServices({
      "POST /api/v1/accounts/o_3/remove": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "only the owner changes an admin's account" } },
      }),
    });
    renderWith(<UserSheet me={meOwner} user={account("o_3", "Alex Le", "member")} onClose={() => {}} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
    const confirm = screen.getByRole("dialog", { name: "Delete Alex Le?" });
    fireEvent.change(within(confirm).getByLabelText(/to confirm/), { target: { value: "o_3@acme.dev" } });
    fireEvent.click(within(confirm).getByRole("button", { name: "Delete account" }));
    expect(await within(confirm).findByText(/only the owner/i)).toBeTruthy();
    expect(within(confirm).queryByRole("button", { name: "Sign in again" })).toBeNull();
  });
});
