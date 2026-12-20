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
    expect(await screen.findByText(/No login\. Only this computer and your network can reach it/)).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Local" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Public" }));
    expect(await screen.findByText(/Login required\. Serves public links/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/server/mode")[0]?.body).toEqual({ mode: "public" });
    expect(screen.getByRole("radio", { name: "Public" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("https://cadenza.example.com")).toBeTruthy();
  });

  it("has no switch when CADENZA_MODE sets it", async () => {
    const { services } = makeServices({ "GET /api/v1/server/mode": () => ({ body: mode("public", true) }) });
    renderWith(<ServerMode />, services);
    expect(await screen.findByText(/set by CADENZA_MODE/)).toBeTruthy();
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
