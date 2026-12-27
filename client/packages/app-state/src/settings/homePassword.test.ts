import { describe, expect, it } from "vitest";
import { homePasswordControl } from "./homePassword.ts";

const owner = { owner_password: true, passkey: true, password: false, email_link: true, mail_ready: false, redirect_uri: "" };

describe("home password settings", () => {
  it("requires both an owner password and a server that supports the choice", () => {
    expect(homePasswordControl(owner)).toBeNull();
    expect(homePasswordControl({ ...owner, owner_password: false, home_password: true })).toBeNull();
  });

  it("keeps the choice separate from whether the password works alone, needs a passkey or is off", () => {
    const off = { ...owner, home_password: false };
    expect(homePasswordControl({ ...off, owner_password_only: true })).toMatchObject({ disabled: false, note: "homeAlone" });
    expect(homePasswordControl({ ...off, password: true })).toMatchObject({ disabled: false, note: "homeWithPasskey" });
    expect(homePasswordControl({ ...off, password: true, passkey: false })).toMatchObject({ disabled: true, note: "homeUnavailable" });
    expect(homePasswordControl(off)).toMatchObject({ disabled: true, note: "homeUnavailable" });
    expect(homePasswordControl({ ...owner, home_password: true })).toMatchObject({ on: true, disabled: false, note: "homeUnavailable" });
  });

  it("warns only when password sign-in is possible or already allowed, including a forced on setting", () => {
    const off = { ...owner, home_password: false, owner_password_only: true };
    expect(homePasswordControl(off)).toMatchObject({ warn: true });
    expect(homePasswordControl({ ...off, home_password_locked: true })).toMatchObject({ warn: false, detail: undefined });
    expect(homePasswordControl({ ...off, home_password_locked: true, home_password: true })).toMatchObject({
      warn: true,
      detail: "homeAlone",
    });
    expect(homePasswordControl({ ...off, home_password_blocked: true })).toMatchObject({ warn: false });
    expect(homePasswordControl({ ...owner, home_password: true })).toMatchObject({ warn: false });
  });

  it("does not offer to enable passwords when the server only offers company sign-in", () => {
    const sso = { on: true, only: true, name: "Work", issuer: "", client_id: "" };
    expect(homePasswordControl({ ...owner, sso, home_password: false, owner_password_only: true })).toMatchObject({ disabled: true });
  });

  it("keeps the server lock when the saved choice is on but passwords are off", () => {
    expect(homePasswordControl({ ...owner, home_password: true, home_password_locked: true })).toMatchObject({
      disabled: true,
      hint: "homeLocked",
      note: "homeUnavailable",
      detail: "homeUnavailable",
    });
  });
});
