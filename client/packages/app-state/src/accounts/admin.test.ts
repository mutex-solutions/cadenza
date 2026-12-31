import { describe, expect, it } from "vitest";
import {
  adminSection,
  adminSections,
  accountQuota,
  dayLabel,
  filterUsers,
  isDisabled,
  lastActiveLabel,
  methodsLabel,
  quotaLabel,
  signupLabel,
  signupReason,
  usageLabel,
} from "./admin.ts";

describe("adminSections", () => {
  it("has every section on a Public server", () => {
    expect(adminSections("public").map((s) => s.key)).toEqual(["users", "invites", "signin", "reports", "log", "server"]);
  });
  it("leaves out invites and sign-in in Local mode", () => {
    expect(adminSections("local").map((s) => s.key)).toEqual(["users", "signin", "reports", "log", "server"]);
  });
  it("finds a section by key, or null", () => {
    expect(adminSection("public", "invites")?.label).toBe("Invites");
    expect(adminSection("local", "invites")).toBeNull();
    expect(adminSection("public", "nope")).toBeNull();
  });
});

describe("users", () => {
  const users = [
    { name: "Mai Tran", email: "mai@acme.dev", role: "admin" },
    { name: "Alex Le", email: "alex@acme.dev", role: "member" },
  ];
  it("filters by every word in name, email or role", () => {
    expect(filterUsers(users, "")).toHaveLength(2);
    expect(filterUsers(users, "mai").map((u) => u.name)).toEqual(["Mai Tran"]);
    expect(filterUsers(users, "acme member").map((u) => u.name)).toEqual(["Alex Le"]);
    expect(filterUsers(users, "zzz")).toEqual([]);
  });
  it("is disabled by status or by suspension", () => {
    expect(isDisabled({ suspended: false, status: "disabled" })).toBe(true);
    expect(isDisabled({ suspended: true, status: "active" })).toBe(true);
    expect(isDisabled({ suspended: false, status: "active" })).toBe(false);
  });
  it("says usage as counts and sizes", () => {
    expect(usageLabel({ artifacts: 1, bytes: 0, machines: 2 })).toBe("1 artifact · 0 MB · 2 CLIs");
  });
  it("says when someone was last active", () => {
    const now = new Date(2026, 11, 20, 12).getTime();
    expect(lastActiveLabel(0, now)).toBe("Never signed in");
    expect(lastActiveLabel(undefined, now)).toBe("Never signed in");
    expect(lastActiveLabel(now - 60_000, now)).toBe("Active today");
    expect(dayLabel(new Date(2026, 11, 19, 23).getTime(), now)).toBe("yesterday");
    expect(dayLabel(new Date(2026, 11, 17).getTime(), now)).toBe("3 days ago");
    expect(dayLabel(new Date(2026, 2, 12).getTime(), now)).toBe("12 Mar 2026");
  });
});

describe("server words", () => {
  it("converts MB to bytes and accepts zero to reset both limits", () => {
    expect(accountQuota("10", "1.5")).toEqual({ max_artifacts: 10, max_bytes: 1572864 });
    expect(accountQuota("0", "0")).toEqual({ max_artifacts: 0, max_bytes: 0 });
    expect(accountQuota("1", "1.2")).toEqual({ max_artifacts: 1, max_bytes: 1258291 });
    expect(accountQuota("1", "0.1")).toEqual({ max_artifacts: 1, max_bytes: 104858 });
    expect(accountQuota("1", String(1234567 / (1024 * 1024)))).toEqual({ max_artifacts: 1, max_bytes: 1234567 });
    expect(accountQuota("1", "-0.1")).toBeNull();
    for (const bad of ["", "-1", "1e20", "abc"]) {
      expect(accountQuota(bad, "1")).toBeNull();
      expect(accountQuota("1", bad)).toBeNull();
    }
    expect(accountQuota("1.5", "2")).toBeNull();
  });
  it("says quotas, sign-up and methods", () => {
    expect(quotaLabel(0, "bytes")).toBe("No limit");
    expect(quotaLabel(5 * 1024 * 1024, "bytes")).toBe("5 MB");
    expect(quotaLabel(1, "artifacts")).toBe("1 artifact");
    expect(quotaLabel(100, "artifacts")).toBe("100 artifacts");
    expect(signupLabel("open")).toMatch(/^Open/);
    expect(signupLabel("invite")).toMatch(/^Invite only/);
    expect(signupLabel(undefined)).toMatch(/^Invite only/);
    expect(methodsLabel(["passkey", "email"])).toBe("Passkeys, Email code");
    expect(methodsLabel([])).toBe("None");
  });
  it("says why open sign-up by email is unavailable", () => {
    const all = { email_link: true, mail_ready: true };
    const sso = { on: true, only: true, name: "", issuer: "", client_id: "" };
    const setting = "Set by CADENZA_SIGNUP on the server.";
    const needs = "CADENZA_SIGNUP is open on the server, but open sign-up needs an email code, and";
    expect(signupReason("invite", "invite", { ...all, email_link: false })).toBe(setting);
    expect(signupReason("open", "open", undefined)).toBe(setting);
    expect(signupReason("invite", "open", { ...all, email_link: false })).toBe(`${needs} Email code is off.`);
    expect(signupReason("invite", "open", { ...all, sso })).toBe("CADENZA_SIGNUP is open on the server, but SSO only is on.");
    expect(signupReason("invite", "open", { ...all, mail_ready: false })).toBe(`${needs} the server can't send email.`);
    expect(signupReason("invite", "open", undefined)).toBe("");
  });
});
