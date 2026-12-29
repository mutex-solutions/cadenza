import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { connectionLine } from "@cadenza/app-state";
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
    expect(screen.getByText("K Q 7, 4 X M")).toBeTruthy();
    expect(screen.getByText(/on Cadenza Hosted, signed in/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "Open Cadenza Hosted" }).getAttribute("href")).toBe(pending.confirm_url);
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://cadenza.mutex.solutions" });
    await waitFor(() => expect(connected).toHaveBeenCalled());
    expect(screen.getByText(/Connected/)).toBeTruthy();
  });

  it("links no page to confirm on that isn't a web address", async () => {
    const { services } = makeServices({ "POST /api/v1/connections": () => ({ body: { ...pending, confirm_url: "tel:123" } }) });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={60_000} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(screen.queryByText("Open Cadenza Hosted")).toBeNull();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
  });

  it("connects another source by its address, and hides Hosted when it's off", async () => {
    const { services, f } = makeServices({ "POST /api/v1/connections": () => ({ body: pending }) });
    renderWith(<ConnectSourceForm here="Home" onConnected={() => {}} hosted={false} pollMs={60_000} />, services);
    expect(screen.queryByRole("button", { name: /Cadenza Hosted/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Connect another source" }));
    fireEvent.change(screen.getByLabelText("Address of the source"), { target: { value: "https://share.acme.test" } });
    fireEvent.click(screen.getByRole("button", { name: "Get a code" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(screen.getByText(/signed in/).textContent).toContain(connectionLine("Home"));
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://share.acme.test" });
  });

  it("shows only the code when the address to confirm at is no page for it", async () => {
    const { services } = makeServices({
      "POST /api/v1/connections": () => ({ body: { ...pending, confirm_url: "https://other.test/login" } }),
    });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={60_000} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("never offers Cadenza Hosted on Cadenza Hosted itself, nor starts from the Welcome's link", () => {
    history.replaceState(null, "", "/settings/sharing?connect=hosted");
    const { services, f } = makeServices({ "POST /api/v1/connections": () => ({ body: pending }) });
    renderWith(<ConnectSourceForm onConnected={() => {}} origin="https://cadenza.mutex.solutions" pollMs={60_000} />, services);
    expect(screen.queryByRole("button", { name: /Cadenza Hosted/ })).toBeNull();
    expect(screen.getByRole("button", { name: "Connect another source" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")).toHaveLength(0);
    history.replaceState(null, "", "/");
  });

  it("checks again after a failed check, so a confirmed code still connects", async () => {
    let polls = 0;
    const { services } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () =>
        ++polls === 1
          ? { status: 503, body: { error: { kind: "unavailable", message: "Busy" } } }
          : { body: { ...pending, status: "connected" } },
    });
    const connected = vi.fn();
    renderWith(<ConnectSourceForm onConnected={connected} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    await waitFor(() => expect(connected).toHaveBeenCalled());
    expect(polls).toBe(2);
  });

  it("offers Check again while a check fails", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => ({ status: 503, body: { error: { kind: "unavailable", message: "Busy" } } }),
    });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Check again" }));
    await waitFor(() => expect(f.of("GET", "/api/v1/connections/cs_1").length).toBeGreaterThan(1));
  });

  it("offers only to start again when the connection can't finish", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "connecting to hosted.test did not finish", fix: "start connecting again" } },
      }),
    });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={5} />, services);
    fireEvent.click(screen.getByRole("button", { name: /Connect Cadenza Hosted/ }));
    const again = await screen.findByRole("button", { name: "Start again" });
    expect(screen.getByRole("alert").textContent).toContain("did not finish");
    expect(screen.queryByText("KQ7-4XM")).toBeNull();
    expect(screen.queryByRole("button", { name: "Check again" })).toBeNull();
    fireEvent.click(again);
    expect(screen.getByRole("button", { name: /Connect Cadenza Hosted/ })).toBeTruthy();
    expect(f.of("GET", "/api/v1/connections/cs_1")).toHaveLength(1);
  });

  it("starts connecting Cadenza Hosted at once when the Welcome sent you here", async () => {
    history.replaceState(null, "", "/settings/sharing?connect=hosted");
    const { services, f } = makeServices({ "POST /api/v1/connections": () => ({ body: pending }) });
    renderWith(<ConnectSourceForm onConnected={() => {}} pollMs={60_000} />, services);
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")).toHaveLength(1);
    expect(location.search).toBe("");
    history.replaceState(null, "", "/");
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
