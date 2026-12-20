import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ConnectSourceForm } from "./ConnectSourceForm.tsx";

const pending = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://hosted.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };

describe("ConnectSourceForm", () => {
  it("connects Cadenza Hosted by code and polls until confirmed", async () => {
    let polls = 0;
    const { services, f } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => ({ body: { ...pending, status: ++polls > 1 ? "connected" : "pending", host_id: "sh_1" } }),
    });
    const connected = vi.fn();
    renderWith(<ConnectSourceForm onConnected={connected} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Open the source to confirm" }).getAttribute("href")).toBe(pending.confirm_url);
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://cadenza.mutex.solutions" });
    await waitFor(() => expect(connected).toHaveBeenCalled());
    expect(screen.getByText(/Connected/)).toBeTruthy();
  });

  it("connects another source by its address, and hides Hosted when it's off", async () => {
    const { services, f } = makeServices({ "POST /api/v1/connections": () => ({ body: pending }) });
    renderWith(<ConnectSourceForm onConnected={() => {}} hosted={false} pollMs={60_000} />, services);
    expect(screen.queryByRole("button", { name: /Cadenza Hosted/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Connect another source" }));
    fireEvent.change(screen.getByLabelText("Address of the source"), { target: { value: "https://share.acme.test" } });
    fireEvent.click(screen.getByRole("button", { name: "Get a code" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://share.acme.test" });
  });

  it("says when the code expired", async () => {
    const { services } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => ({ body: { ...pending, status: "expired" } }),
    });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect(await screen.findByText(/code expired/)).toBeTruthy();
  });
});
