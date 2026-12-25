import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { connectionLine } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import ConnectPage from "./ConnectPage.tsx";

afterEach(() => history.replaceState(null, "", "/"));

describe("ConnectPage", () => {
  it("names the asking server and connects it by its code", async () => {
    history.replaceState(null, "", "/connect?code=KQ7-4XM");
    const { services, f } = makeServices({
      "GET /api/v1/connections/pending/KQ7-4XM": () => ({ body: { name: "vm2", from: "203.0.113.4", created: 0, expires: 0 } }),
      "POST /api/v1/connections/approve": () => ({ body: { name: "vm2" } }),
    });
    renderWith(<ConnectPage />, services);
    expect(screen.queryByRole("main")).toBeNull();
    expect(await screen.findByText(`Once connected, ${connectionLine("vm2")} It can't read your library.`)).toBeTruthy();
    expect(screen.getByText("203.0.113.4")).toBeTruthy();
    expect(screen.getByText("K Q 7, 4 X M")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/connections/approve")[0]?.body).toEqual({ code: "KQ7-4XM" }));
    expect((await screen.findByRole("status")).textContent).toBe("Connected. You can close this tab.");
  });

  it("refuses", async () => {
    history.replaceState(null, "", "/connect?code=AAA-BBB");
    const { services, f } = makeServices({
      "GET /api/v1/connections/pending/AAA-BBB": () => ({ body: { name: "x", from: "", created: 0, expires: 0 } }),
      "POST /api/v1/connections/deny": () => ({ body: {} }),
    });
    renderWith(<ConnectPage />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Refuse" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/connections/deny")).toHaveLength(1));
  });
});
