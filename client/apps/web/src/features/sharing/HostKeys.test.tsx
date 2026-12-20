import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { HostKeys } from "./HostKeys.tsx";

describe("HostKeys", () => {
  it("shows a new key once and stops one", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/host-keys": () => ({ body: { keys: [{ id: "hk1", label: "Another server", created_at: 0 }] } }),
      "POST /api/v1/host-keys": () => ({ body: { id: "hk2", key: "cz_hk_secret" } }),
      "DELETE /api/v1/host-keys/hk1": () => ({ body: {} }),
    });
    renderWith(<HostKeys />, services);
    fireEvent.click(screen.getByRole("button", { name: "Make a host key" }));
    expect(await screen.findByText("cz_hk_secret")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Stop" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/host-keys/hk1")).toHaveLength(1));
  });
});
