import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { PublicLinkForm } from "./PublicLinkForm.tsx";

describe("PublicLinkForm", () => {
  it("publishes to the chosen host", async () => {
    const { services, f } = makeServices({ "POST /v1/artifacts/t_1/copies": () => ({ body: sent() }) });
    const done = vi.fn();
    renderWith(<PublicLinkForm id="t_1" hosts={[host()]} onDone={done} />, services);
    fireEvent.click(screen.getByRole("checkbox", { name: /Keep in sync/ }));
    fireEvent.click(screen.getByRole("button", { name: "Make public link" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: true });
  });
  it("points to Settings without a host that publishes", () => {
    const { services } = makeServices({});
    renderWith(<PublicLinkForm id="t_1" hosts={[host({ publishes: false })]} onDone={() => {}} />, services);
    expect(screen.getByText(/Settings → Sources/)).toBeTruthy();
  });
});
