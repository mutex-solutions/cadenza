import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { HostKeys } from "./HostKeys.tsx";

describe("HostKeys", () => {
  it("lists the servers that publish here and disconnects one after asking", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/host-keys": () => ({ body: { keys: [{ id: "hk1", label: "vm2", created_at: 0 }] } }),
      "DELETE /api/v1/host-keys/hk1": () => ({ body: {} }),
    });
    renderWith(<HostKeys />, services);
    expect(await screen.findByText("vm2")).toBeTruthy();
    expect(screen.queryByText(/Make a host key/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Disconnect" }));
    const ask = screen.getByRole("dialog", { name: "Disconnect vm2?" });
    expect(f.of("DELETE", "/api/v1/host-keys/hk1")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Disconnect" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/host-keys/hk1")).toHaveLength(1));
  });

  it("shows nothing when no server publishes here", async () => {
    const { services } = makeServices({ "GET /api/v1/host-keys": () => ({ body: { keys: [] } }) });
    const { container } = renderWith(<HostKeys />, services);
    await waitFor(() => expect(container.textContent).toBe(""));
  });
});
