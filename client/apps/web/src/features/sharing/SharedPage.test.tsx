import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { shared } from "./fixtures.ts";
import SharedPage from "./SharedPage.tsx";

describe("SharedPage", () => {
  it("lists requests and copies, filters by person, and undoes an answer", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/shared": () => ({ body: { items: [shared(), shared({ id: "c2", state: "accepted", title: "Plan", version: 1 })] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
      "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "declined" }) }),
      "POST /api/v1/shared/c1/undo": () => ({ body: shared() }),
    });
    renderWith(<SharedPage />, services);
    expect(await screen.findByText(/Plan · from Mai/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Decline" }));
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/c1/undo")).toHaveLength(1));
    fireEvent.click(screen.getByRole("button", { name: "Only from Mai" }));
    await waitFor(() => expect(f.calls.some((c) => c.url.includes("from=o_mai"))).toBe(true));
  });

  it("shows an error (not the empty state) on a failed load and clears it after retry", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/shared": () =>
        fail
          ? { status: 500, body: { error: { kind: "internal", message: "shared down" } } }
          : { body: { items: [shared({ state: "accepted", title: "Plan", version: 1 })] } },
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
    });
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("Shared down.")).toBeTruthy();
    expect(screen.queryByText("Nothing shared with you yet.")).toBeNull();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/Plan · from Mai/)).toBeTruthy();
    expect(screen.queryByText("Shared down.")).toBeNull();
    expect(screen.queryByText("Nothing shared with you yet.")).toBeNull();
  });
});
