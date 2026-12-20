import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { ShareDialog } from "./ShareDialog.tsx";

describe("ShareDialog", () => {
  it("offers every way to share and lists the copies sent", async () => {
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [host()] } }),
      "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [sent()] } }),
    });
    renderWith(<ShareDialog id="t_1" title="Plan" link="https://c.test/a/t_1" onClose={() => {}} />, services);
    expect(screen.getByText("Link on your server")).toBeTruthy();
    expect(screen.getByText("Send to a person")).toBeTruthy();
    expect(await screen.findByText("Public link on Mutex")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Publish a copy to Mutex" })).toBeTruthy();
    expect(screen.queryByText(/Sharing version/)).toBeNull();
  });
  it("says which version is shared", async () => {
    const { services } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [host()] } }),
      "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [] } }),
    });
    renderWith(<ShareDialog id="t_1" title="Plan" link="https://c.test/a/t_1" version={1} latest={2} onClose={() => {}} />, services);
    expect(screen.getByText("Sharing version 1 of 2")).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Publish a copy to Mutex" })).toBeTruthy();
    expect((screen.getByRole("switch", { name: /Keep in sync/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
