import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ConnectRow } from "./ConnectRow.tsx";

const pending = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://hosted.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };
const hostedRow = {
  kind: "connect" as const,
  hosted: true,
  lead: "Make public links",
  title: "Connect Cadenza Hosted",
  address: "cadenza.mutex.solutions",
  line: "Home is private. A link anyone can open lives on Cadenza Hosted.",
};
const otherRow = { kind: "connect" as const, hosted: false, title: "Connect another source", address: "", line: "A Public source." };

describe("ConnectRow", () => {
  it("connects Cadenza Hosted by code, in place, and says when it is confirmed", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => ({ body: { ...pending, status: "connected", host_id: "h1" } }),
    });
    const connected = vi.fn();
    renderWith(<ConnectRow row={hostedRow} onConnected={connected} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Make public links: Connect Cadenza Hosted" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://cadenza.mutex.solutions" });
    await waitFor(() => expect(connected).toHaveBeenCalled());
  });
  it("asks for the address of another source", async () => {
    const { services, f } = makeServices({ "POST /api/v1/connections": () => ({ body: pending }) });
    renderWith(<ConnectRow row={otherRow} onConnected={() => {}} pollMs={60_000} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect another source/ }));
    fireEvent.change(screen.getByLabelText("Address of the source"), { target: { value: "https://share.acme.test" } });
    fireEvent.click(screen.getByRole("button", { name: "Get a code" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://share.acme.test" });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: /Connect another source/ })).toBeTruthy();
  });
  it("says why a source could not be reached", async () => {
    const { services } = makeServices({
      "POST /api/v1/connections": () => ({ status: 502, body: { error: { kind: "unavailable", message: "Can't reach that source" } } }),
    });
    renderWith(<ConnectRow row={hostedRow} onConnected={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect((await screen.findByRole("alert")).textContent).toContain("Can't reach that source");
  });
});
