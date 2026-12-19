import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ServerMode } from "./ServerMode.tsx";

const mode = (m: string, locked = false) => ({ mode: m, locked, public_url: "https://cadenza.example.com", email: false });

describe("ServerMode", () => {
  it("switches Local to Public and says what each means", async () => {
    const { services, f } = makeServices({
      "GET /v1/server/mode": () => ({ body: mode("local") }),
      "POST /v1/server/mode": () => ({ body: mode("public") }),
    });
    renderWith(<ServerMode canChange />, services);
    expect(await screen.findByText(/No login\. Only this computer and your network can reach it/)).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: "Public" }));
    expect(await screen.findByText(/Login required\. Serves public links/)).toBeTruthy();
    expect(f.of("POST", "/v1/server/mode")[0]?.body).toEqual({ mode: "public" });
    expect(screen.getByRole("radio", { name: "Public" }).getAttribute("aria-checked")).toBe("true");
  });

  it("shows the control locked when CADENZA_MODE sets it", async () => {
    const { services } = makeServices({ "GET /v1/server/mode": () => ({ body: mode("public", true) }) });
    renderWith(<ServerMode canChange />, services);
    expect(await screen.findByText(/set by CADENZA_MODE/)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getByText("Public")).toBeTruthy();
    expect(screen.getByText("https://cadenza.example.com")).toBeTruthy();
  });

  it("shows why the server refused a switch", async () => {
    const { services } = makeServices({
      "GET /v1/server/mode": () => ({ body: mode("public") }),
      "POST /v1/server/mode": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "Local mode is one person's space, and this server has 3 accounts" } },
      }),
    });
    renderWith(<ServerMode canChange />, services);
    fireEvent.click(await screen.findByRole("radio", { name: "Local" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Local mode?" });
    fireEvent.click(within(confirm).getByRole("button", { name: "Switch to Local" }));
    expect(await within(confirm).findByRole("alert")).toBeTruthy();
    expect(within(confirm).getByText(/this server has 3 accounts/)).toBeTruthy();
  });

  it("asks before switching to Local, and Cancel leaves the mode alone", async () => {
    const { services, f } = makeServices({ "GET /v1/server/mode": () => ({ body: mode("public") }) });
    renderWith(<ServerMode canChange />, services);
    fireEvent.click(await screen.findByRole("radio", { name: "Local" }));
    const confirm = screen.getByRole("dialog", { name: "Switch to Local mode?" });
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(f.of("POST", "/v1/server/mode")).toHaveLength(0);
    expect(screen.getByRole("radio", { name: "Public" }).getAttribute("aria-checked")).toBe("true");
  });

  it("lets only admins change it", async () => {
    const { services } = makeServices({ "GET /v1/server/mode": () => ({ body: mode("local") }) });
    renderWith(<ServerMode canChange={false} />, services);
    expect(await screen.findByText("Local")).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });
});
