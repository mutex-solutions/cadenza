import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";

beforeEach(() => history.replaceState(null, "", "/settings/account"));

function open(sso: object | undefined, start: { status?: number; body?: unknown } = { body: { url: "https://id.acme.dev/auth?x" } }) {
  const go = vi.fn();
  const { services, f } = makeServices({
    "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [], sso } }),
    "POST /api/v1/auth/sso/start": () => start,
    "POST /api/v1/auth/logout": () => ({ status: 204 }),
  });
  // Without new passkeys, as with SSO only: the company account still shows.
  renderWith(<PasskeysPanel canAdd={false} go={go} />, services);
  return { f, go };
}

const refused = (reason: string) => ({
  status: 403,
  body: {
    error: { kind: "forbidden", message: "Connecting Acme SSO needs a sign-in from the last 10 minutes.", fix: "Ask your admin.", reason },
  },
});
const connect = () => screen.findByRole("button", { name: "Connect Acme SSO" });

it("connects the company account of somebody signed in, and comes back here", async () => {
  const { f, go } = open({ name: "Acme SSO", connected: false });
  expect(await screen.findByText("Use for sign-in.")).toBeTruthy();
  fireEvent.click(await connect());
  await waitFor(() => expect(go).toHaveBeenCalledWith("https://id.acme.dev/auth?x"));
  expect(f.of("POST", "/api/v1/auth/sso/start")[0]!.body).toEqual({ return: "/settings/account" });
});

it("says that it is connected, without a button", async () => {
  open({ name: "Acme SSO", connected: true });
  expect(await screen.findByText("Connected")).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("offers to sign in again when the sign-in is too old", async () => {
  const { go } = open({ name: "Acme SSO", connected: false }, refused("sso_sign_in_again"));
  fireEvent.click(await connect());
  expect((await screen.findByRole("alert")).textContent).toContain("To connect it, sign in again first.");
  fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
  await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fsettings%2Faccount"));
});

it("never offers to sign out who could not come back", async () => {
  open({ name: "Acme SSO", connected: false }, refused("sso_only"));
  fireEvent.click(await connect());
  expect((await screen.findByRole("alert")).textContent).toContain("Ask your admin.");
  expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
});

it("shows nothing where the server has no company sign-in", async () => {
  const { f } = open(undefined);
  await waitFor(() => expect(f.of("GET", "/api/v1/auth/passkeys")).toHaveLength(1));
  expect(screen.queryByRole("heading")).toBeNull();
});
