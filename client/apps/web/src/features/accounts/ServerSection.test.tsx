import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { whenHeard } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { atLeast, checkText, emailText, ServerSection } from "./ServerSection.tsx";

const status = {
  version: "0.2.7",
  mode: "public",
  signup: "invite",
  web_sources: false,
  email: { configured: true, ok: true, detail: "nothing sent since the server started" },
  storage: { configured: true, ok: true, detail: "S3" },
  push: { configured: false, ok: false },
  turnstile: { configured: true, ok: true },
  fair_use: false,
  quotas: { max_artifacts: 5000, max_bytes: 0 },
};

describe("ServerSection", () => {
  it("shows the server's health and default limits from admin-status", async () => {
    const { services } = makeServices({
      "GET /api/v1/server/mode": () => ({ body: { mode: "public", locked: false, public_url: "https://c.example", email: true } }),
      "GET /api/v1/version": () => ({ body: { server: "0.2.7", mode: "public", signup: "invite" } }),
      "GET /api/v1/admin/status": () => ({ body: status }),
    });
    renderWith(<ServerSection onModeChange={() => undefined} />, services);
    expect(await screen.findByText("Configured · nothing sent since the server started")).toBeTruthy();
    expect(screen.getByText("Working · S3")).toBeTruthy();
    expect(screen.getByText("Not set up")).toBeTruthy();
    expect(screen.getByText("Working")).toBeTruthy();
    expect(await screen.findByText("0.2.7")).toBeTruthy();
    expect(screen.getByText("Invite only")).toBeTruthy();
    expect(screen.getByText("Fair use limits").closest("li")?.textContent).toContain("Off");
    expect(screen.getByText("5,000 artifacts, no file limit")).toBeTruthy();
  });

  it.each([
    [["sso"], "Company SSO"],
    [["sso", "email"], "Invite or company SSO"],
  ] as const)("shows who can join with %j", async (methods, label) => {
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { server: "0.2.7", mode: "public", signup: "invite", signin_methods: methods } }),
      "GET /api/v1/admin/status": () => ({ body: status }),
    });
    renderWith(<ServerSection onModeChange={() => undefined} />, services);
    await screen.findByText("0.2.7");
    expect(screen.getByText(label)).toBeTruthy();
  });

  it("tells the other sections what the server says it can do", async () => {
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { server: "0.2.7", mode: "public", features: ["share"] } }),
      "GET /api/v1/admin/status": () => ({ body: status }),
    });
    const heard = vi.fn();
    whenHeard(services.client, heard);
    renderWith(<ServerSection onModeChange={() => undefined} />, services);
    await vi.waitFor(() => expect(heard).toHaveBeenCalledWith(["share"]));
  });

  it("asks for health only from servers that have it", () => {
    expect(atLeast("0.2.7", "0.2.7")).toBe(true);
    expect(atLeast("v0.2.8-3-gabc-dirty", "0.2.7")).toBe(true);
    expect(atLeast("0.10.0", "0.2.7")).toBe(true);
    expect(atLeast("0.2.6", "0.2.7")).toBe(false);
  });

  it("words each check", () => {
    expect(checkText({ configured: false, ok: false })).toEqual({ text: "Not set up", bad: false });
    expect(checkText({ configured: true, ok: true, detail: "disk" })).toEqual({ text: "Working · disk", bad: false });
    expect(checkText({ configured: true, ok: false })).toEqual({ text: "Failing", bad: true });
  });

  it("tells how the last email went and when, and claims nothing before one was sent", () => {
    const now = Date.now();
    const at = now - 5 * 60_000;
    expect(emailText({ configured: false, ok: false }, now)).toEqual({ text: "Not set up", bad: false });
    expect(emailText({ configured: true, ok: true }, now)).toEqual({ text: "Configured", bad: false });
    expect(emailText({ configured: true, ok: true, at }, now)).toEqual({ text: "Last one sent 5 min ago", bad: false });
    expect(emailText({ configured: true, ok: false, at, detail: "connecting to the mail server failed" }, now)).toEqual({
      text: "Last one failed 5 min ago · connecting to the mail server failed",
      bad: true,
    });
    expect(emailText({ configured: true, ok: false, detail: "failing: the server log says why" }, now).bad).toBe(true);
  });
});
