import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host } from "./fixtures.ts";
import { SourcesSection } from "./SourcesSection.tsx";

describe("SourcesSection", () => {
  it("does not offer incoming publishing in Local mode", async () => {
    const { services, f } = makeServices({ "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }) });
    renderWith(<SourcesSection name="Home" publicMode={false} />, services);
    expect(await screen.findByRole("button", { name: /Connect Cadenza Hosted/ })).toBeTruthy();
    expect(f.of("GET", "/api/v1/host-keys")).toHaveLength(0);
  });
  it("lists the share hosts and offers to connect Cadenza Hosted by code", async () => {
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [host()] } }),
      "GET /api/v1/host-keys": () => ({ body: { keys: [] } }),
    });
    renderWith(<SourcesSection name="Home" />, services);
    expect(await screen.findByDisplayValue("Mutex")).toBeTruthy();
    expect(screen.getByRole("button", { name: /Connect Cadenza Hosted/ })).toBeTruthy();
  });

  it('names the source that publishes, never "This server"', async () => {
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [host()] } }),
      "GET /api/v1/host-keys": () => ({ body: { keys: [] } }),
    });
    const { container } = renderWith(<SourcesSection name="Cadenza Hosted" publicMode />, services);
    expect(await screen.findByRole("switch", { name: "Cadenza Hosted publishes copies to Mutex" })).toBeTruthy();
    expect(screen.getByText(/Where public pages from Cadenza Hosted go/)).toBeTruthy();
    expect(container.textContent).not.toMatch(/This server|stays private/);
  });

  it("keeps whether new public pages stay up to date, for Share to start with", async () => {
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
      "GET /api/v1/host-keys": () => ({ body: { keys: [] } }),
    });
    renderWith(<SourcesSection name="Home" />, services);
    expect(screen.getByText(/^This browser only\./)).toBeTruthy();
    const sync = screen.getByRole("switch", { name: "Keep new public pages up to date" });
    expect(sync.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(sync);
    expect(sync.getAttribute("aria-checked")).toBe("true");
    expect(syncNewCopiesPref.get()).toBe(true);
    syncNewCopiesPref.set(false);
  });

  it("shows a failed host load with retry and clears the error on success", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "hosts down" } } } : { body: { hosts: [host()] } },
      "GET /api/v1/host-keys": () => ({ body: { keys: [] } }),
    });
    renderWith(<SourcesSection name="Home" />, services);
    expect(await screen.findByText("Hosts down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByDisplayValue("Mutex")).toBeTruthy();
    expect(screen.queryByText("Hosts down.")).toBeNull();
  });
});
