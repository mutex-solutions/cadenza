import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { account, meOwner } from "./fixtures.ts";
import { UsersSection } from "./UsersSection.tsx";

const invite = { id: "iv_1", email: "bo@acme.dev", role: "member", invited_by: "Long", created_at: Date.now(), expires_at: Date.now() };

function setup(me = meOwner) {
  let accounts = [
    account("o_1", "Long", "owner", { last_active_at: Date.now() }),
    account("o_2", "Mai Tran", "admin", { last_active_at: 0 }),
    account("o_3", "Alex Le", "member", { last_active_at: Date.now() }),
  ];
  const s = makeServices({
    "GET /api/v1/accounts": () => ({ body: { accounts } }),
    "GET /api/v1/invites": () => ({ body: { invites: [invite] } }),
    "POST /api/v1/accounts/o_3/role": () => {
      accounts = accounts.map((a) => (a.id === "o_3" ? { ...a, role: "admin" } : a));
      return { body: {} };
    },
    "POST /api/v1/accounts/o_3/quota": () => ({ body: {} }),
    "POST /api/v1/accounts/o_3/suspend": (c) => {
      const { suspended } = c.body as { suspended: boolean };
      accounts = accounts.map((a) => (a.id === "o_3" ? { ...a, suspended, status: suspended ? "disabled" : "active" } : a));
      return { body: {} };
    },
    "POST /api/v1/accounts/o_3/remove": () => {
      accounts = accounts.filter((a) => a.id !== "o_3");
      return { body: {} };
    },
  });
  renderWith(<UsersSection me={me} />, s.services);
  return s;
}

describe("Admin → Users", () => {
  it("lists users with role, joined, last active and usage, and pending invites", async () => {
    setup();
    const list = await screen.findByRole("list", { name: "Users" });
    expect(within(list).getByText("o_3@acme.dev")).toBeTruthy();
    expect(within(list).getByText("Long (you)")).toBeTruthy();
    expect(within(list).getAllByText(/Active today/)).toHaveLength(2);
    expect(within(list).getByText(/Never signed in/)).toBeTruthy();
    expect(within(list).getAllByText("3 artifacts · 2 MB · 1 CLI")).toHaveLength(3);
    expect(within(list).getByText("bo@acme.dev")).toBeTruthy();
    expect(within(list).getByText(/^Member · invited /)).toBeTruthy();
    expect(screen.getByText(/Admins never see anyone's content/)).toBeTruthy();
  });

  it("names two members with the same name apart for a screen reader", async () => {
    const { services } = makeServices({
      "GET /api/v1/accounts": () => ({
        body: { accounts: [account("o_3", "Alex Le", "member"), account("o_4", "Alex Le", "member"), account("o_5", "", "member")] },
      }),
    });
    renderWith(<UsersSection me={{ ...meOwner, mode: "local" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Alex Le, o_4@acme.dev, member" }));
    expect(within(screen.getByRole("dialog")).getByText("o_4@acme.dev")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Alex Le, o_3@acme.dev, member" })).toBeTruthy();
    // Without a name the email is the name, and is said once.
    expect(screen.getByRole("button", { name: "o_5@acme.dev, member" })).toBeTruthy();
  });

  it("searches by name, email or role", async () => {
    setup();
    await screen.findByRole("list", { name: "Users" });
    fireEvent.change(screen.getByLabelText("Search"), { target: { value: "alex" } });
    const list = screen.getByRole("list", { name: "Users" });
    expect(within(list).getByText("Alex Le")).toBeTruthy();
    expect(within(list).queryByText("Mai Tran")).toBeNull();
    fireEvent.change(screen.getByLabelText("Search"), { target: { value: "nobody-here" } });
    expect(screen.getByText(/No one matches/)).toBeTruthy();
  });

  it("changes a role and disables a member from their sheet", async () => {
    const { f } = setup();
    fireEvent.click(await screen.findByRole("button", { name: "Alex Le, o_3@acme.dev, member" }));
    let sheet = screen.getByRole("dialog", { name: "Alex Le" });
    fireEvent.click(within(sheet).getByRole("button", { name: "Make admin" }));
    expect(await screen.findByText("Alex Le is now an admin")).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/role")[0]?.body).toEqual({ role: "admin" });

    fireEvent.click(screen.getByRole("button", { name: "Alex Le, o_3@acme.dev, admin" }));
    sheet = screen.getByRole("dialog", { name: "Alex Le" });
    fireEvent.click(within(sheet).getByRole("button", { name: "Disable Alex" }));
    expect(await screen.findByText(/Alex Le is disabled/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/suspend")[0]?.body).toEqual({ suspended: true });
    expect(await screen.findByText("Disabled")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Alex Le, o_3@acme.dev, admin" }));
    fireEvent.click(screen.getByRole("button", { name: "Enable Alex" }));
    expect(await screen.findByText("Alex Le can sign in again")).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/suspend")[1]?.body).toEqual({ suspended: false });
  });

  it("omits last activity when an older server doesn't send it", async () => {
    const { services } = makeServices({
      "GET /api/v1/accounts": () => ({
        body: { accounts: [account("o_1", "Long", "owner", { last_active_at: undefined as unknown as number })] },
      }),
    });
    renderWith(<UsersSection me={{ ...meOwner, mode: "local" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Long, o_1@acme.dev, owner" }));
    expect(screen.queryByText(/Never signed in|Last active/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Edit quota" })).toBeNull();
  });

  it("checks limits and saves the quota in artifacts and bytes", async () => {
    const { f } = setup({ ...meOwner, owner_id: "o_2", role: "admin" });
    fireEvent.click(await screen.findByRole("button", { name: "Alex Le, o_3@acme.dev, member" }));
    fireEvent.click(screen.getByRole("button", { name: "Edit quota" }));
    const save = screen.getByRole("button", { name: "Save quota" });
    fireEvent.change(screen.getByLabelText("Artifact limit"), { target: { value: "-1" } });
    fireEvent.click(save);
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/quota")).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("Artifact limit"), { target: { value: "10" } });
    fireEvent.change(screen.getByLabelText("Storage limit (MB)"), { target: { value: "1.5" } });
    fireEvent.click(save);
    expect(await screen.findByText("Updated quota for Alex Le")).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/quota")[0]?.body).toEqual({ max_artifacts: 10, max_bytes: 1572864 });
  });

  it("deletes only after the email is typed", async () => {
    const { f } = setup();
    fireEvent.click(await screen.findByRole("button", { name: "Alex Le, o_3@acme.dev, member" }));
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Delete account" }));
    const confirm = screen.getByRole("dialog", { name: "Delete Alex Le?" });
    const button = within(confirm).getByRole("button", { name: "Delete account" }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    fireEvent.change(within(confirm).getByLabelText(/Type o_3@acme.dev to confirm/), { target: { value: "wrong" } });
    expect(button.disabled).toBe(true);
    expect(f.of("POST", "/api/v1/accounts/o_3/remove")).toHaveLength(0);
    fireEvent.change(within(confirm).getByLabelText(/Type o_3@acme.dev to confirm/), { target: { value: "o_3@acme.dev" } });
    fireEvent.click(within(confirm).getByRole("button", { name: "Delete account" }));
    expect(await screen.findByText(/Deleted Alex Le/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/accounts/o_3/remove")[0]?.body).toEqual({ confirm: "o_3@acme.dev" });
    await waitFor(() => expect(screen.queryByText("Alex Le")).toBeNull());
  });

  it("gives an admin no actions on another admin or the owner", async () => {
    setup({ ...meOwner, owner_id: "o_2", role: "admin" });
    fireEvent.click(await screen.findByRole("button", { name: "Long, o_1@acme.dev, owner" }));
    const sheet = screen.getByRole("dialog", { name: "Long" });
    expect(within(sheet).getByText("Only the owner can change this account.")).toBeTruthy();
    expect(within(sheet).queryByRole("button", { name: /Delete|Disable|Make|quota/ })).toBeNull();
  });
});
