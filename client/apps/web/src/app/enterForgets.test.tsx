/** What a tab keeps to outlast a reload, an invite link and the screen for the emailed code, goes when somebody enters there. */
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { stubPasskeys } from "../features/signin/webauthn.fake.ts";
import { App } from "./App.tsx";
import { libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

const nobody = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
const token = "cz_join_mine";
const kept = () => JSON.stringify({ ...sessionStorage });

/** The app opened in this tab: a reload is another one, with what the tab and the address kept. */
function open({ account = "", setup = false } = {}) {
  const at = { account, setup };
  const enters = () => {
    at.account = "bo";
    at.setup = false;
    return { body: { token: "t", expires: 1 } };
  };
  const s = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: at.setup } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: true, password: true } }),
    "GET /api/v1/me": () => (at.account ? { body: { owner_id: at.account, role: "member" } } : nobody),
    "GET /api/v1/library": () => libPage([]),
    "POST /api/v1/auth/email": () => ({ body: { attempt: "att1", expires: 1, resend_in: 30 } }),
    "POST /api/v1/auth/email/code": enters,
    "POST /api/v1/auth/email/finish": enters,
    "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: { challenge: "abc" } } }),
    "POST /api/v1/auth/passkey/finish": enters,
    "POST /api/v1/auth/setup": enters,
    "POST /api/v1/invite-links/join": enters,
  });
  return { at, close: renderWith(<App />, s.services).unmount };
}
/** Goes to another address in this tab, as a link or the address bar does: the page ends without taking its screens down. */
function leaveFor(page: { close: () => void }, address: string) {
  const had = { ...sessionStorage } as Record<string, string>;
  page.close();
  for (const [k, v] of Object.entries(had)) sessionStorage.setItem(k, v);
  history.replaceState(null, "", address);
}
const press = async (name: string) => fireEvent.click(await screen.findByRole("button", { name }));
const type = async (label: string, value: string) => fireEvent.change(await screen.findByLabelText(label), { target: { value } });
async function askForCode() {
  await type("Email", "mai@acme.dev");
  await press("Email me a sign-in code");
  await screen.findByText("Enter the code we sent to mai@acme.dev.");
  await waitFor(() => expect(kept()).toContain("att1"));
}
/** This tab opened an invite link, then sign-in, where an emailed code was asked for. */
async function tabWithBoth() {
  history.replaceState(null, "", `/signin/email#token=${token}`);
  const invited = open();
  await screen.findByLabelText("Your name");
  leaveFor(invited, "/signin");
  const page = open();
  await askForCode();
  expect(kept()).toContain(token);
  return page;
}

beforeEach(() => void stubPasskeys());
afterEach(() => {
  vi.unstubAllGlobals();
  sessionStorage.clear();
});

it.each<[string, (page: { close: () => void }) => Promise<unknown>]>([
  ["the emailed code", async () => (await type("Code", "123456"), press("Sign in"))],
  ["the emailed link", async (page) => (leaveFor(page, "/signin/email#token=tok1"), open())],
  ["a passkey", async () => press("Continue with a passkey")],
  ["the company's sign-in, which comes back signed in", async (page) => (leaveFor(page, "/signin"), open({ account: "bo" }))],
  [
    "another invite link",
    async (page) => {
      leaveFor(page, "/signin/email#token=cz_join_other");
      open();
      await type("Your name", "Bo");
      await press("Join as a member");
    },
  ],
  [
    "setup",
    async (page) => {
      leaveFor(page, "/");
      open({ setup: true });
      await type("Password", "made-up one");
      await type("Type it again", "made-up one");
      await press("Save password");
    },
  ],
])("somebody who enters by %s leaves nothing of it in the tab", async (_, enter) => {
  await enter(await tabWithBoth());
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  expect(kept()).not.toMatch(/cz_join_|mai@acme|att1/);
});

it("whoever entered comes to the app, not to the invite link, at the address it opened", async () => {
  const page = await tabWithBoth();
  await press("Continue with a passkey");
  await screen.findByText(/Nothing here yet/);
  leaveFor(page, "/signin/email");
  open({ account: "bo" });
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  expect(screen.queryByLabelText("Your name")).toBeNull();
});

it("a kept invite link counts only at the address it opened", async () => {
  leaveFor(await tabWithBoth(), "/");
  open({ account: "ana" });
  expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  expect(screen.queryByLabelText("Your name")).toBeNull();
});

it("a sign-out in another tab leaves the invite link here", async () => {
  history.replaceState(null, "", `/signin/email#token=${token}`);
  localStorage.setItem("cadenza.signedIn", "1");
  const page = open({ account: "ana" });
  await screen.findByLabelText("Your name");
  localStorage.removeItem("cadenza.signedIn");
  await act(async () => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.signedIn", oldValue: "1", newValue: null })));
  expect(await screen.findByLabelText("Your name")).toBeTruthy();
  leaveFor(page, "/signin/email");
  open();
  expect(await screen.findByLabelText("Your name")).toBeTruthy();
});

it("a sign-out in another tab leaves the screen for the emailed code here", async () => {
  history.replaceState(null, "", "/signin");
  const page = open();
  await askForCode();
  await act(async () => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.signedIn", oldValue: "1", newValue: null })));
  expect(await screen.findByLabelText("Code")).toBeTruthy();
  leaveFor(page, "/signin");
  open();
  expect(await screen.findByText("Enter the code we sent to mai@acme.dev.")).toBeTruthy();
});
