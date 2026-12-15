import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host } from "./fixtures.ts";
import { SourcesSection } from "./SourcesSection.tsx";

describe("SourcesSection", () => {
  it("lists the share hosts and the host keys", async () => {
    const { services } = makeServices({
      "GET /v1/share-hosts": () => ({ body: { hosts: [host()] } }),
      "GET /v1/host-keys": () => ({ body: { keys: [] } }),
    });
    renderWith(<SourcesSection />, services);
    expect(await screen.findByDisplayValue("Mutex")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Host keys" })).toBeTruthy();
  });
});
