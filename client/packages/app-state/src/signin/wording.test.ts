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
    [entry("signin", { method: "invite" }), "Signed in with an invite link"],
    [entry("signin", { method: "passkey" }), "Signed in with a passkey"],
    [entry("signin", { method: "email" }), "Signed in with an email code or link"],
    [entry("email_code_sent", { method: "email" }), "Sign-in code emailed"],
    [entry("email_code_locked", { method: "email" }), "Sign-in code locked after too many wrong tries"],
    [entry("signin_failed", { method: "email" }), "Failed sign-in with an email code or link"],
    [entry("signin", { method: "sso" }), "Signed in with Acme SSO"],
    [entry("signin", { method: "recovery" }), "Signed in with a recovery code"],
    [entry("signin", { method: "code", detail: "approved by code on iPhone 12" }), "Signed in, approved by code on iPhone 12"],
    [entry("signin", { method: "code" }), "Signed in with a code from a signed-in device"],
    [entry("signin_failed"), "Failed sign-in"],
    [entry("signin_failed", { method: "password" }), "Failed sign-in with a password"],
    [entry("token_reuse"), "Sign-in used twice: the device was signed out"],
    [entry("password_reset"), "Owner password reset. All devices and agents signed out."],
    [entry("device_ended", { detail: "everywhere else" }), "Signed out everywhere else"],
    [entry("passkey_added", { detail: "Laptop" }), "Passkey added: Laptop"],
    [entry("settings_changed"), "Sign-in settings changed"],
    [entry("handle_removed", { detail: "@bad.word" }), "An admin removed @bad.word"],
    [entry("handle_removed"), "An admin removed your @name"],
    [entry("something_new"), "something_new"],
  ])("%j reads %s", (e, want) => {
    expect(securityEntryText(e, "Acme SSO")).toBe(want);
  });

  it("says in words that an admin took the @name away", () => {
    expect(securityEntryText(entry("handle_removed", { detail: "@bad.word" }))).toBe("An admin removed @bad.word");
    expect(securityEntryText(entry("handle_removed"))).toBe("An admin removed your @name");
  });

  it.each(["passkey_removed", "settings_changed", "device_ended"])("%s says it was done on the server's command line", (kind) => {
    expect(securityEntryText(entry(kind, { detail: "on the server's command line" }))).toContain("on the server's command line");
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
    expect(deviceSubtitle({ ...d, last_used_at: new Date(1970, 0, 5).getTime() }, 30 * 24 * 3600_000)).toBe("Hanoi · 1970-01-05");
  });
  it("tells two devices with one name apart by when each signed in", () => {
    const a = {
      id: "a",
      name: "Browser",
      kind: "browser",
      where: "127.0.0.1",
      method: "passkey",
      created_at: now - 3 * 3600_000,
      last_used_at: now,
    };
    const b = { ...a, id: "b", created_at: now - 9 * 60_000, last_used_at: now - 9 * 60_000 };
    const other = { ...a, id: "c", name: "Chrome on Linux" };
    const all = [a, b, other];
    expect(deviceSubtitle(a, now, all)).toBe("127.0.0.1 · signed in 3 h ago · last used now");
    expect(deviceSubtitle(b, now, all)).toBe("127.0.0.1 · signed in 9 min ago · last used 9 min ago");
    expect(deviceSubtitle(other, now, all)).toBe("127.0.0.1 · now");
  });
});

describe("sign-in page rules", () => {
  it("checks emails loosely", () => {
    expect(looksLikeEmail("you@acme.dev")).toBe(true);
    expect(looksLikeEmail("you@acme")).toBe(false);
  });

  it("refuses http issuers", () => {
    expect(issuerProblem("http://id.acme.dev")).toBe("The issuer must be an https address");
    expect(issuerProblem("  ")).toBe("The issuer URL is required");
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
