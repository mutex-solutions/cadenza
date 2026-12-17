import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AccountList } from "./AccountList.tsx";
import { account, meOwner } from "./fixtures.ts";

describe("AccountList", () => {
  it("lists accounts with roles and usage, and changes a member's role and suspension", async () => {
    let accounts = [account("o_1", "Long", "owner"), account("o_2", "Mai Tran", "admin"), account("o_3", "Alex Le", "member")];
    const { services, f } = makeServices({
      "GET /v1/accounts": () => ({ body: { accounts } }),
      "POST /v1/accounts/o_3/role": () => {
        accounts = accounts.map((a) => (a.id === "o_3" ? { ...a, role: "admin" } : a));
        return { body: {} };
      },
      "POST /v1/accounts/o_2/suspend": () => {
        accounts = accounts.map((a) => (a.id === "o_2" ? { ...a, suspended: true } : a));
        return { body: {} };
      },
    });
    renderWith(<AccountList me={meOwner} />, services);
    const list = await screen.findByRole("list", { name: "Accounts" });
    expect(within(list).getByText("Long (you)")).toBeTruthy();
    expect(within(list).getAllByText(/3 artifacts · 2 MB/)).toHaveLength(3);
    expect(within(list).getByText(/Admin: manages accounts, sign-in and reports/)).toBeTruthy();
    expect(screen.getByText(/Admins never see anyone's content/)).toBeTruthy();
    // The owner's own row has no buttons.
    expect(within(list).getAllByRole("button", { name: "Suspend" })).toHaveLength(2);

    fireEvent.click(within(list).getByRole("button", { name: "Make admin" }));
    await waitFor(() => expect(within(list).getAllByRole("button", { name: "Make member" })).toHaveLength(2));
    expect(f.of("POST", "/v1/accounts/o_3/role")[0]?.body).toEqual({ role: "admin" });

    fireEvent.click(within(list).getAllByRole("button", { name: "Suspend" })[0]!);
    expect(await within(list).findByRole("button", { name: "Lift suspension" })).toBeTruthy();
    expect(f.of("POST", "/v1/accounts/o_2/suspend")[0]?.body).toEqual({ suspended: true });
  });

  it("gives an admin no buttons on other admins", async () => {
    const me = { ...meOwner, owner_id: "o_2", role: "admin" };
    const { services } = makeServices({
      "GET /v1/accounts": () => ({ body: { accounts: [account("o_2", "Mai", "admin"), account("o_4", "Bo", "admin")] } }),
    });
    renderWith(<AccountList me={me} />, services);
    await screen.findByText("Bo");
    expect(screen.queryByRole("button")).toBeNull();
  });
});
