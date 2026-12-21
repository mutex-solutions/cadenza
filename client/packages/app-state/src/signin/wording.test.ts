import { describe, expect, it } from "vitest";
import { appRequest } from "./appRequest.ts";
import {
  deviceSubtitle,
  issuerProblem,
  linkToken,
  looksLikeEmail,
  methodPhrase,
  parseDomains,
  securityEntryDetail,
  securityEntryText,
  signinButtons,
} from "./wording.ts";

const entry = (kind: string, extra = {}) => ({ id: "sl_1", at: 0, kind, ...extra });

describe("security log wording", () => {
  it.each([
    [entry("signin", { method: "passkey" }), "Signed in with a passkey"],
    [entry("signin", { method: "email" }), "Signed in with an email code or link"],
    [entry("email_code_sent", { method: "email" }), "Sign-in code emailed"],
    [entry("email_code_locked", { method: "email" }), "Sign-in code locked after too many wrong tries"],
    [entry("signin_failed", { method: "email" }), "Failed sign-in with an email code or link"],
    [entry("signin", { method: "sso" }), "Signed in with Acme SSO"],
    [entry("signin", { method: "recovery" }), "Signed in with a recovery code"],
    [entry("signin_failed"), "Failed sign-in"],
    [entry("signin_failed", { method: "password" }), "Failed sign-in with a password"],
    [entry("token_reuse"), "Sign-in used twice: the device was signed out"],
    [entry("device_ended", { detail: "everywhere else" }), "Signed out everywhere else"],
    [entry("passkey_added", { detail: "Laptop" }), "Passkey added: Laptop"],
    [entry("settings_changed"), "Sign-in settings changed"],
    [entry("something_new"), "something_new"],
  ])("%j reads %s", (e, want) => {
    expect(securityEntryText(e, "Acme SSO")).toBe(want);
  });

  it("joins device and address", () => {
    expect(securityEntryDetail(entry("signin", { device: "Firefox on Linux", where: "203.0.113.7" }))).toBe(
      "Firefox on Linux · 203.0.113.7",
    );
    expect(securityEntryDetail(entry("signin"))).toBe("");
  });

  it("names unknown methods as given", () => {
    expect(methodPhrase("app")).toBe("the app");
    expect(methodPhrase(undefined)).toBe("an unknown method");
  });
});

describe("devices", () => {
  const now = 10 * 3600_000;
  it("shows where and how long ago", () => {
    const d = {
      id: "d",
      name: "Firefox",
      kind: "browser",
      where: "Hanoi",
      method: "passkey",
      created_at: 0,
      last_used_at: now - 2 * 3600_000,
    };
    expect(deviceSubtitle(d, now)).toBe("Hanoi · 2 h ago");
    expect(deviceSubtitle({ ...d, kind: "app", where: "", last_used_at: now }, now)).toBe("Cadenza app · now");
    expect(deviceSubtitle({ ...d, approved_by: "Firefox on Linux" }, now)).toBe("approved by code on Firefox on Linux · Hanoi · 2 h ago");
  });
});

describe("sign-in page rules", () => {
  it("checks emails loosely", () => {
    expect(looksLikeEmail("you@acme.dev")).toBe(true);
    expect(looksLikeEmail("you@acme")).toBe(false);
  });

  it("refuses http issuers", () => {
    expect(issuerProblem("http://id.acme.dev")).toBe("The issuer must be an https address");
    expect(issuerProblem("https://id.acme.dev/realms/acme")).toBeUndefined();
  });

  it("parses domains", () => {
    expect(parseDomains("Acme.dev, @example.com  x.org")).toEqual(["acme.dev", "example.com", "x.org"]);
  });

  it("hides everything but SSO when SSO only", () => {
    const m = { passkey: true, email_link: true, password: true, sso: { name: "Acme SSO" } };
    expect(signinButtons({ ...m, sso_only: true })).toEqual({ passkey: false, sso: "Acme SSO", email: false, password: false });
    expect(signinButtons(m)).toEqual({ passkey: true, sso: "Acme SSO", email: true, password: true });
  });

  it("reads the link token and the app request", () => {
    expect(linkToken("#token=abc")).toBe("abc");
    expect(linkToken("")).toBeUndefined();
    expect(appRequest("?app_challenge=c&app_redirect=cadenza%3A%2F%2Fsignin")).toEqual({ challenge: "c", redirect: "cadenza://signin" });
    expect(appRequest("?app_challenge=c")).toBeUndefined();
  });
});
