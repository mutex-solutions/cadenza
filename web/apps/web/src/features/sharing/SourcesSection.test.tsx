import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { syncNewCopiesPref } from "../../app/prefs.ts";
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

  it("keeps whether new public copies stay in sync, for Share to start with", async () => {
    const { services } = makeServices({
      "GET /v1/share-hosts": () => ({ body: { hosts: [] } }),
      "GET /v1/host-keys": () => ({ body: { keys: [] } }),
    });
    renderWith(<SourcesSection />, services);
    const sync = screen.getByRole("switch", { name: "Keep new public copies in sync" });
    expect(sync.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(sync);
    expect(sync.getAttribute("aria-checked")).toBe("true");
    expect(syncNewCopiesPref.get()).toBe(true);
    syncNewCopiesPref.set(false);
  });
});
