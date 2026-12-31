/** Two tabs with the same invite link: the second opens the account the first one made, and the first keeps its recovery codes. */
import { act, fireEvent, screen } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { App } from "./App.tsx";
import { libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

const nobody = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };

/** A tab at the invite link, in a browser where joined says that another tab joined already. */
function openTab(joined: boolean) {
  const at = { account: joined ? "bo" : "" };
  const s = makeServices({
    "GET /api/v1/version": () => ({
      body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false, features: ["invite-link-check"] },
    }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
    "GET /api/v1/me": () => (at.account ? { body: { owner_id: at.account, role: "member" } } : nobody),
    "GET /api/v1/library": () => libPage([]),
    "POST /api/v1/invite-links/check": () => ({ body: at.account ? { joined: true } : {} }),
    "POST /api/v1/invite-links/join": () => {
      at.account = "bo";
      return { body: { recovery_codes: ["one-use"] } };
    },
  });
  renderWith(<App />, s.services);
  return s.f;
}
const elsewhere = (key: string, oldValue: string | null, newValue: string) =>
  act(async () => {
    localStorage.setItem(key, newValue);
    window.dispatchEvent(new StorageEvent("storage", { key, oldValue, newValue }));
  });

beforeEach(() => history.replaceState(null, "", "/signin/email#token=cz_join_mine"));

it("opens the account another tab just joined with, without asking for a name", async () => {
  const f = openTab(true);
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  expect(f.of("POST", "/api/v1/invite-links/join")).toHaveLength(0);
  expect(location.pathname).toBe("/");
  expect(JSON.stringify({ ...sessionStorage })).not.toContain("cz_join_mine");
});

it("keeps the recovery codes on screen when another tab opens the account", async () => {
  openTab(false);
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  fireEvent.click(screen.getByRole("button", { name: "Join as a member" }));
  await screen.findByText("one-use");
  await elsewhere("cadenza.account", null, "bo");
  await elsewhere("cadenza.signedIn", null, "2");
  expect(screen.queryByText("one-use")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "I saved them" }));
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
});
