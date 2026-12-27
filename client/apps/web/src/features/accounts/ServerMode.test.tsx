import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ServerMode } from "./ServerMode.tsx";

const mode = (m: string, locked = false) => ({ mode: m, locked, public_url: "https://cadenza.example.com", email: false });

describe("ServerMode", () => {
  it("switches Local to Public with the segmented control", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/server/mode": () => ({ body: mode("local") }),
      "POST /api/v1/server/mode": () => ({ body: mode("public") }),
    });
    renderWith(<ServerMode />, services);
    expect(await screen.findByText(/You sign in with the password on this server/)).toBeTruthy();
    expect(screen.getByText(/approve them under Settings → Clients/)).toBeTruthy();
    expect(screen.queryByText(/No login|share host/)).toBeNull();
    expect(screen.getByRole("radio", { name: "Local" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Public" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Public mode?" });
    expect(f.of("POST", "/api/v1/server/mode")).toHaveLength(0);
    // This server has no email: said before the switch in a line; the settings are on Invites.
    expect(confirm.textContent).toContain("this server can't send any yet");
    expect(confirm.textContent).not.toContain("People join by email");
    expect(confirm.textContent).not.toContain("CADENZA_SMTP");
    expect(confirm.textContent).toContain("you invite them");
    expect(confirm.textContent).toContain("The server also serves public pages");
    expect(confirm.textContent).not.toContain("public links");
    fireEvent.click(within(confirm).getByRole("button", { name: "Switch to Public" }));
    expect(await screen.findByText(/You invite them, and each signs in/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/server/mode")[0]?.body).toEqual({ mode: "public" });
    expect(screen.getByRole("radio", { name: "Public" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("https://cadenza.example.com")).toBeTruthy();
  });

  it("leaves the mode alone when you cancel, and says nothing about email where it works", async () => {
    const { services, f } = makeServices({ "GET /api/v1/server/mode": () => ({ body: { ...mode("local"), email: true } }) });
    renderWith(<ServerMode />, services);
    fireEvent.click(await screen.findByRole("radio", { name: "Public" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Public mode?" });
    expect(confirm.textContent).not.toContain("can't send");
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("radio", { name: "Local" }).getAttribute("aria-checked")).toBe("true");
    expect(f.of("POST", "/api/v1/server/mode")).toHaveLength(0);
  });

  it("says before the switch, and after it, that open sign-up lets anyone make an account", async () => {
    const open = (m: string) => ({ ...mode(m), email: true, open_signup: true });
    const { services, f } = makeServices({
      "GET /api/v1/server/mode": () => ({ body: open("local") }),
      "POST /api/v1/server/mode": () => ({ body: open("public") }),
    });
    renderWith(<ServerMode />, services);
    fireEvent.click(await screen.findByRole("radio", { name: "Public" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Public mode?" });
    expect(confirm.textContent).toMatch(/Anyone who can open this server .* without an invite, because the server has CADENZA_SIGNUP=open/);
    expect(confirm.textContent).not.toContain("you invite them, and each signs in");
    expect(f.of("POST", "/api/v1/server/mode")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Switch to Public" }));
    expect(await screen.findByText(/Anyone who verifies an email address can create one/)).toBeTruthy();
    expect(screen.queryByText(/You invite them/)).toBeNull();
  });

  it("says a Public server serves public pages, not public links", async () => {
    const open = (m: string) => ({ ...mode(m), open_signup: true });
    const { services } = makeServices({ "GET /api/v1/server/mode": () => ({ body: open("public") }) });
    renderWith(<ServerMode />, services);
    expect(await screen.findByText(/Serves public pages and what you send to people/)).toBeTruthy();
    expect(screen.queryByText(/public links/)).toBeNull();
  });

  it("has no switch when CADENZA_MODE sets it", async () => {
    const { services } = makeServices({ "GET /api/v1/server/mode": () => ({ body: mode("public", true) }) });
    renderWith(<ServerMode />, services);
    expect(await screen.findByText(/Set by CADENZA_MODE/)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getByText("Public")).toBeTruthy();
  });

  it("asks before switching to Local, shows a refusal, and Cancel leaves it alone", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/server/mode": () => ({ body: mode("public") }),
      "POST /api/v1/server/mode": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "Local mode is one person's space, and this server has 3 accounts" } },
      }),
    });
    renderWith(<ServerMode />, services);
    fireEvent.click(await screen.findByRole("radio", { name: "Local" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Local mode?" });
    fireEvent.click(within(confirm).getByRole("button", { name: "Switch to Local" }));
    expect(await within(confirm).findByText(/this server has 3 accounts/)).toBeTruthy();
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(f.of("POST", "/api/v1/server/mode")).toHaveLength(1);
    expect(screen.getByText("Public")).toBeTruthy();
  });
});
