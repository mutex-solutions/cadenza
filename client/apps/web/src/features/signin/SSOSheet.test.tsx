import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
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

const refused = {
  status: 403,
  body: {
    error: {
      kind: "forbidden",
      message: "Connecting Acme SSO to your account needs a sign-in from the last 10 minutes.",
      fix: "What to do first.",
    },
  },
};

function open(s: SigninSettings) {
  const go = vi.fn();
  const { services, f } = makeServices({
    "POST /api/v1/auth/sso/start": () => refused,
    "POST /api/v1/auth/logout": () => ({ status: 204 }),
  });
  renderWith(<SSOSheet settings={s} onSaved={() => {}} onClose={() => {}} go={go} />, services);
  return { f, go };
}

it("says why Test sign-in can't connect the account, and signs in again on the way back here", async () => {
  const { f, go } = open(settings());
  fireEvent.click(screen.getByRole("button", { name: "Test sign-in" }));
  expect((await screen.findByRole("alert")).textContent).toMatch(/last 10 minutes.*What to do first/);
  expect(go).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
  await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fadmin%2Fsignin"));
  expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(1);
});

it("doesn't offer to sign out while SSO only is on", async () => {
  open(settings({ only: true }));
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
