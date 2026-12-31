/** "Join this server" from an invite link outlasts a reload, in its own tab and only until somebody joined. */
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { App } from "./App.tsx";
import { libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

const nobody = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
const token = "cz_join_mine";

/** The app opened in this tab: a reload is another one, with what the tab and the address kept. */
function open(account = "") {
  const at = { account };
  const s = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
    "GET /api/v1/me": () => (at.account ? { body: { owner_id: at.account, role: "member" } } : nobody),
    "GET /api/v1/library": () => libPage([]),
    "POST /api/v1/invite-links/join": () => {
      at.account = "bo";
      return { body: { recovery_codes: ["one-use"] } };
    },
  });
  return { at, f: s.f, close: renderWith(<App />, s.services).unmount };
}
const join = async () => {
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  fireEvent.click(screen.getByRole("button", { name: "Join as a member" }));
};

beforeEach(() => history.replaceState(null, "", `/signin/email#token=${token}`));

it.each([
  ["signed out", ""],
  ["signed in to another account", "ana"],
])("a reload keeps the invite link while %s", async (_, account) => {
  const first = open(account);
  await screen.findByLabelText("Your name");
  expect(location.href).not.toContain(token);
  expect(JSON.stringify({ ...localStorage })).not.toContain(token);
  first.close();

  const { f } = open(account);
  await join();
  expect(await screen.findByText("one-use")).toBeTruthy();
  expect(f.of("POST", "/api/v1/invite-links/join").map((c) => c.body)).toEqual([expect.objectContaining({ token, name: "Bo" })]);
});

it("forgets the invite link once joined, before the recovery codes are put away", async () => {
  const first = open();
  await join();
  await screen.findByText("one-use");
  expect(JSON.stringify({ ...sessionStorage })).not.toContain(token);
  first.close();
  open("bo");
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
});

it("the app's own address opens sign-in, as before", async () => {
  const first = open();
  await screen.findByLabelText("Your name");
  first.close();
  history.replaceState(null, "", "/");
  open();
  expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
});

it("still follows a sign-in in another tab", async () => {
  const { at } = open();
  await screen.findByLabelText("Your name");
  at.account = "ana";
  localStorage.setItem("cadenza.signedIn", "2");
  await act(async () => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.signedIn", oldValue: null, newValue: "2" })));
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  await waitFor(() => expect(location.pathname).toBe("/"));
});
