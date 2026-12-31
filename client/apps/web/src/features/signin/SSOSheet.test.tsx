import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { SigninSettings } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { SSOSheet } from "./SSOSheet.tsx";

const settings = (sso: object = {}) =>
  ({
    passkey: true,
    email_link: true,
    password: false,
    mail_ready: true,
    owner_password: true,
    redirect_uri: "https://cadenza.example.com/auth/sso/callback",
    sso: { on: true, name: "Acme SSO", issuer: "https://id.acme.dev", client_id: "cadenza", ...sso },
  }) as SigninSettings;

const refused = (reason?: string) => ({
  status: 403,
  body: {
    error: {
      kind: "forbidden",
      message: "Connecting Acme SSO to your account needs a sign-in from the last 10 minutes.",
      fix: "What to do first.",
      reason,
    },
  },
});

function open(s: SigninSettings, reason?: string) {
  const go = vi.fn();
  const { services, f } = makeServices({
    "POST /api/v1/auth/sso/start": () => refused(reason),
    "POST /api/v1/auth/logout": () => ({ status: 204 }),
  });
  renderWith(<SSOSheet settings={s} onSaved={() => {}} onClose={() => {}} go={go} />, services);
  return { f, go };
}

afterEach(() => vi.restoreAllMocks());

it("says before Save that company SSO stays on, and what still works beside it", () => {
  open(settings({ on: false }));
  expect(screen.getAllByText(/SSO only/)).toHaveLength(1);
  expect(screen.getByText(/can't be switched off in the app\. Leave this switch off to allow other ways to sign in too\./)).toBeTruthy();
});

it.each([
  ["whole pixels", Math.trunc, 37.6, 238],
  ["whole pixels at a half-pixel boundary", Math.trunc, 37.5, 238],
  ["fractions of a pixel", (v: number) => v, 37.6, 237.6],
])("leaves its buttons where they stand at each press in a browser that scrolls by %s", async (_, keeps, height, stays) => {
  open(settings());
  const button = screen.getByRole("button", { name: "Test sign-in" });
  const sheet = button.closest(".dlg-b") as HTMLElement;
  let scrolled = 200;
  Object.defineProperty(sheet, "scrollTop", { get: () => scrolled, set: (v: number) => (scrolled = keeps(v)) });
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
    () => ({ top: 700.2 + (screen.queryByRole("alert") ? height : 0) - scrolled }) as DOMRect,
  );
  for (let press = 0; press < 5; press++) {
    fireEvent.click(button);
    await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
    await waitFor(() => expect(button).toHaveProperty("disabled", false));
    expect(scrolled).toBeCloseTo(stays, 6);
  }
});

it("says once what to do before Test sign-in, and signs in again on the way back here", async () => {
  const { f, go } = open(settings());
  fireEvent.click(screen.getByRole("button", { name: "Test sign-in" }));
  const said = await screen.findByRole("alert");
  expect(said.textContent).toBe("Sign in again, then choose Test sign-in within 10 minutes.Sign in again");
  expect(screen.queryByText(/What to do first/)).toBeNull();
  expect(go).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
  await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fadmin%2Fsignin"));
  expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(1);
});

it("offers the owner to sign in again also while SSO only is on", async () => {
  const { go } = open(settings({ only: true }), "sso_sign_in_again");
  fireEvent.click(screen.getByRole("button", { name: "Test sign-in" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign in again" }));
  await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fadmin%2Fsignin"));
});

it.each([["sso_only"], [undefined]])("doesn't offer to sign out for good while SSO only is on (%s)", async (reason) => {
  open(settings({ only: true }), reason);
  fireEvent.click(screen.getByRole("button", { name: "Test sign-in" }));
  expect((await screen.findByRole("alert")).textContent).toContain("What to do first");
  expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
});

it("asks for the secret again when the issuer is another one", () => {
  open(settings());
  const secret = () => screen.getByLabelText<HTMLInputElement>("Client secret");
  const issuer = (value: string) => fireEvent.change(screen.getByLabelText("Issuer URL"), { target: { value } });
  expect(secret().placeholder).toBe("Saved. Type to replace it");
  issuer(" https://id.acme.dev/ ");
  expect(secret().placeholder).toBe("Saved. Type to replace it");
  expect(screen.queryByText(/Another issuer needs its own secret/)).toBeNull();
  issuer("https://login.acme.dev");
  expect(secret().placeholder).toBe("");
  expect(screen.getByText(/Another issuer needs its own secret/)).toBeTruthy();
});

it("says with Google that its Workspace domains count, and what an empty field allows", () => {
  open(settings({ issuer: "https://accounts.google.com" }));
  const google = "Your Google Workspace domains, such as example.com. If empty, anybody with a Google account can join.";
  const others = "Separate with commas. Leave empty to allow anyone your provider signs in.";
  expect(screen.getByLabelText("Who can join")).toBeTruthy();
  expect(screen.getByText(google)).toBeTruthy();
  expect(screen.queryByText(others)).toBeNull();
  const issuer = screen.getByLabelText("Issuer URL");
  fireEvent.change(issuer, { target: { value: "https://id.acme.dev" } });
  expect(screen.getByLabelText("Who can join (email domains)")).toBeTruthy();
  expect(screen.getByText(others)).toBeTruthy();
  expect(screen.queryByText(google)).toBeNull();
  fireEvent.change(issuer, { target: { value: " https://accounts.google.com/ " } });
  expect(screen.getByLabelText("Who can join")).toBeTruthy();
  expect(screen.getByText(google)).toBeTruthy();
});
