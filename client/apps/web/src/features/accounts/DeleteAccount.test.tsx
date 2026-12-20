import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AccountData } from "./AccountSettings.tsx";
import { DeleteAccount } from "./DeleteAccount.tsx";
import { meOwner } from "./fixtures.ts";

const member = { owner_id: "o_2", role: "member", email: "Sam@acme.dev", name: "Sam", mode: "public" };
const stale = {
  status: 403,
  body: { error: { kind: "forbidden", message: "this needs a sign-in from the last 10 minutes" } },
};

function open() {
  fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
  return screen.getByRole("dialog", { name: "Delete your account?" });
}

describe("Settings → Data → Delete account (F-2)", () => {
  it("is in Settings → Data for a member, never for the owner", () => {
    const { services } = makeServices({});
    const { unmount } = renderWith(<AccountData me={member} onDeleted={() => {}} />, services);
    expect(screen.getByRole("button", { name: "Delete account" })).toBeTruthy();
    unmount();
    renderWith(<AccountData me={meOwner} onDeleted={() => {}} />, services);
    expect(screen.queryByRole("button", { name: "Delete account" })).toBeNull();
  });

  it("deletes only once the email is typed, then signs out here", async () => {
    const onDeleted = vi.fn();
    const { services, f } = makeServices({ "POST /api/v1/account/delete": () => ({ body: {} }) });
    renderWith(<DeleteAccount me={member} onDeleted={onDeleted} />, services);
    const dlg = open();
    expect(within(dlg).getByRole("link", { name: "Export everything first" }).getAttribute("href")).toBe("/api/v1/account/export");
    const go = within(dlg).getByRole("button", { name: "Delete account" }) as HTMLButtonElement;
    expect(go.disabled).toBe(true);
    fireEvent.change(within(dlg).getByLabelText("Type Sam@acme.dev to confirm"), { target: { value: "sam@acme.dev " } });
    expect(go.disabled).toBe(false);
    fireEvent.click(go);
    await waitFor(() => expect(onDeleted).toHaveBeenCalledTimes(1));
    expect(f.of("POST", "/api/v1/account/delete")).toHaveLength(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("offers Sign in again when the sign-in is older than 10 minutes, and comes back to Settings → Data", async () => {
    const go = vi.fn();
    const onDeleted = vi.fn();
    const { services } = makeServices({ "POST /api/v1/account/delete": () => stale, "POST /api/v1/auth/logout": () => ({ body: {} }) });
    renderWith(<DeleteAccount me={member} onDeleted={onDeleted} go={go} />, services);
    const dlg = open();
    fireEvent.change(within(dlg).getByLabelText(/to confirm/), { target: { value: "Sam@acme.dev" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Delete account" }));
    fireEvent.click(await within(dlg).findByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fsettings%2Fdata"));
    expect(onDeleted).not.toHaveBeenCalled();
  });

  it("shows other refusals without Sign in again", async () => {
    const { services } = makeServices({
      "POST /api/v1/account/delete": () => ({
        status: 400,
        body: { error: { kind: "invalid", message: "type your email address to confirm" } },
      }),
    });
    renderWith(<DeleteAccount me={member} onDeleted={() => {}} />, services);
    const dlg = open();
    fireEvent.change(within(dlg).getByLabelText(/to confirm/), { target: { value: "Sam@acme.dev" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Delete account" }));
    expect(await within(dlg).findByText(/type your email/i)).toBeTruthy();
    expect(within(dlg).queryByRole("button", { name: "Sign in again" })).toBeNull();
  });
});
