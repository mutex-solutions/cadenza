import { describe, expect, it } from "vitest";
import { capabilitiesOf, signInTitle } from "./capabilities.ts";
import { serverAdminUrl, visibleSettings } from "../settings/visible.ts";

describe("capabilitiesOf", () => {
  it("reads a v0.2.7 server", () => {
    const c = capabilitiesOf({
      mode: "public",
      signup: "open",
      signin_methods: ["passkey", "email", "carrier-pigeon"],
      push: true,
      share_hosts: false,
      web_sources: true,
      legal: { terms_version: "2026-12", terms_url: "https://x.test/terms" },
    });
    expect(c).toEqual({
      mode: "public",
      signup: "open",
      signinMethods: ["passkey", "email"],
      push: true,
      shareHosts: false,
      webSources: true,
      hostedOff: false,
      termsVersion: "2026-12",
      termsUrl: "https://x.test/terms",
    });
  });

  it("reads the capability shapes: push for web and apps, and the list of share hosts", () => {
    expect(capabilitiesOf({ push: { web: true, apps: false }, share_hosts: [] })).toMatchObject({ push: false, shareHosts: true });
    expect(capabilitiesOf({ push: { web: false, apps: true }, share_hosts: ["s.test"] })).toMatchObject({ push: true, shareHosts: true });
  });

  it("reads an older server as invite-only with unknown capabilities", () => {
    const c = capabilitiesOf({ mode: "local", legal: {} });
    expect(c.signup).toBe("invite");
    expect(c.signinMethods).toBeNull();
    expect(c.push).toBeNull();
    expect(c.shareHosts).toBeNull();
    expect(c.webSources).toBe(false);
  });

  it("asks no terms when sign-up is invite-only", () => {
    expect(capabilitiesOf({ signup: "invite", legal: { terms_version: "1" } }).termsVersion).toBe("");
  });

  it("reads only a web address as where the terms are", () => {
    const at = (terms_url: unknown) => capabilitiesOf({ legal: { terms_url } }).termsUrl;
    for (const url of ["tel:123", "cadenza://add-source?url=https://x.test", "javascript:alert(1)", "/terms", 7]) expect(at(url)).toBe("");
    expect(at("http://192.168.1.5:7380/terms")).toBe("http://192.168.1.5:7380/terms");
  });

  it("survives garbage", () => {
    expect(capabilitiesOf(null).mode).toBe("local");
    expect(capabilitiesOf("x").signup).toBe("invite");
  });
});

describe("signInTitle", () => {
  it("offers to create an account only when sign-up is open", () => {
    expect(signInTitle({ signup: "open" }, "a.test")).toBe("Sign in or create an account");
    expect(signInTitle({ signup: "invite" }, "a.test")).toBe("Sign in to a.test");
  });
});

describe("visibleSettings", () => {
  const pub = capabilitiesOf({ mode: "public", push: true, share_hosts: true, signin_methods: ["passkey"] });
  it("shows Server admin to owners and admins on a Public server only", () => {
    expect(visibleSettings(pub, "owner").serverAdmin).toBe(true);
    expect(visibleSettings(pub, "admin").serverAdmin).toBe(true);
    expect(visibleSettings(pub, "member").serverAdmin).toBe(false);
    expect(visibleSettings(capabilitiesOf({ mode: "local" }), "owner").serverAdmin).toBe(false);
  });

  it("hides what the server can't do", () => {
    const v = visibleSettings(capabilitiesOf({ mode: "public", push: false, share_hosts: false, signin_methods: [] }), "member");
    expect(v).toEqual({ notifications: false, devices: false, signIn: false, publicCopies: false, serverAdmin: false });
  });

  it("keeps sections an older server didn't describe", () => {
    const v = visibleSettings(capabilitiesOf({ mode: "local" }), undefined);
    expect(v).toEqual({ notifications: true, devices: true, signIn: false, publicCopies: true, serverAdmin: false });
  });
});

describe("serverAdminUrl", () => {
  it("is /admin on the server's own origin", () => {
    expect(serverAdminUrl("https://cadenza.example.com/some/path")).toBe("https://cadenza.example.com/admin");
    expect(serverAdminUrl("http://192.168.1.20:7380")).toBe("http://192.168.1.20:7380/admin");
  });
});
