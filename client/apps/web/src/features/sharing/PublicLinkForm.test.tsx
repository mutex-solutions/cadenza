import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { ServicesProvider } from "../../app/services.tsx";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { PublicLinkForm } from "./PublicLinkForm.tsx";

describe("PublicLinkForm", () => {
  it("publishes to the chosen host", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) });
    const done = vi.fn();
    renderWith(<PublicLinkForm id="t_1" hosts={[host()]} onDone={done} />, services);
    fireEvent.click(screen.getByRole("switch", { name: /Keep in sync/ }));
    fireEvent.click(screen.getByRole("button", { name: "Publish a copy" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: true });
  });
  it("publishes the round chosen", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) });
    renderWith(<PublicLinkForm id="t_1" hosts={[host()]} version={1} onDone={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Publish a copy" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 1 }));
  });
  it("disables and clears Keep in sync for an older round", async () => {
    syncNewCopiesPref.set(true);
    try {
      const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) });
      renderWith(<PublicLinkForm id="t_1" hosts={[host()]} version={1} latest={2} onDone={() => {}} />, services);
      const sync = screen.getByRole("switch", { name: /Keep in sync/ }) as HTMLButtonElement;
      expect(sync.disabled).toBe(true);
      expect(sync.getAttribute("aria-checked")).toBe("false");
      fireEvent.click(screen.getByRole("button", { name: "Publish a copy" }));
      await waitFor(() =>
        expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 1 }),
      );
    } finally {
      syncNewCopiesPref.set(false);
    }
  });
  it("can publish once the hosts arrive after it first shows", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) });
    const view = renderWith(<PublicLinkForm id="t_1" hosts={[]} onDone={() => {}} />, services);
    view.rerender(
      <ServicesProvider value={services}>
        <PublicLinkForm id="t_1" hosts={[host()]} onDone={() => {}} />
      </ServicesProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Publish a copy" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toMatchObject({ host_id: "h1" }));
  });
  it("points to Settings without a host that publishes", () => {
    const { services } = makeServices({});
    renderWith(<PublicLinkForm id="t_1" hosts={[host({ publishes: false })]} onDone={() => {}} />, services);
    expect(screen.getByText(/Settings → Sources/)).toBeTruthy();
  });
});
