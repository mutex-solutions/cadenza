import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { shared } from "./fixtures.ts";
import { ShareRequests } from "./ShareRequests.tsx";

describe("ShareRequests", () => {
  it("shows only requests, answers one, and undoes it from the message", async () => {
    let waiting = true;
    const { services, f } = makeServices({
      "GET /api/v1/shared": () => ({
        body: { items: [...(waiting ? [shared()] : []), shared({ id: "c2", state: "accepted", title: "Plan", version: 1 })] },
      }),
      "POST /api/v1/shared/c1/decide": () => {
        waiting = false;
        return { body: shared({ state: "declined" }) };
      },
      "POST /api/v1/shared/c1/undo": () => {
        waiting = true;
        return { body: shared() };
      },
    });
    renderWith(<ShareRequests />, services);
    expect(await screen.findByRole("heading", { name: "Share requests" })).toBeTruthy();
    expect(screen.getByText(/Mai wants to share an artifact/)).toBeTruthy();
    expect(screen.queryByText(/Plan/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(screen.queryByRole("heading", { name: "Share requests" })).toBeNull());
    const toast = services.toaster.getState();
    expect(toast?.text).toBe("Declined. Mai isn't told");
    toast?.undo?.();
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/c1/undo")).toHaveLength(1));
    expect(await screen.findByText(/Mai wants to share an artifact/)).toBeTruthy();
  });

  it("asks for invitations to artifacts, and offers Undo only for declining one", async () => {
    const invited = shared({ id: "t1", what: "original", kind: "canvas", role: "view" });
    for (const [button, undo] of [
      ["Accept this time", false],
      ["Decline", true],
    ] as const) {
      const { services, f } = makeServices({
        "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
        "GET /api/v1/shared": () => ({ body: { items: [invited] } }),
        "POST /api/v1/shared/t1/decide": () => ({ body: invited }),
      });
      await services.client.call("version").then((v) => heardFeatures(services.client, v.features));
      const page = renderWith(<ShareRequests />, services);
      fireEvent.click(await screen.findByRole("button", { name: button }));
      await waitFor(() => expect(services.toaster.getState()).toBeTruthy());
      expect(!!services.toaster.getState()?.undo).toBe(undo);
      expect(new URL(f.of("GET", "/api/v1/shared")[0]!.url, "http://x").searchParams.get("what")).toBe("copy,page,original");
      page.unmount();
    }
  });

  it("shows a public page somebody new tells you about, where the server has them, and answers it", async () => {
    const page = shared({ id: "pg1", what: "page", kind: "canvas" });
    let waiting = [page];
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["give"] } }),
      // The server lists pages only to an app that asks for them.
      "GET /api/v1/shared": ({ url }) => ({ body: { items: url.includes("pages=true") ? waiting : [] } }),
      "POST /api/v1/shared/pg1/decide": () => ((waiting = []), { body: { ...page, state: "accepted", title: "Price list" } }),
    });
    renderWith(<ShareRequests />, services);
    expect(await screen.findByText("Mai sent you a public page")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Accept this time" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/pg1/decide")[0]?.body).toMatchObject({ decision: "once" }));
    await waitFor(() => expect(screen.queryByText("Mai sent you a public page")).toBeNull());
  });

  it("asks an older server for no pages", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: [] } }),
      "GET /api/v1/shared": () => ({ body: { items: [shared()] } }),
    });
    renderWith(<ShareRequests />, services);
    expect(await screen.findByText(/Mai wants to share an artifact/)).toBeTruthy();
    expect(f.of("GET", "/api/v1/shared")[0]?.url).not.toContain("pages");
  });

  it("shows nothing when no request waits", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/shared": () => ({ body: { items: [shared({ state: "accepted", title: "Plan", version: 1 })] } }),
    });
    const view = renderWith(<ShareRequests />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/shared")).toHaveLength(1));
    expect(view.container.textContent).toBe("");
  });

  it("says when the requests didn't load, and retries", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/shared": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "shared down" } } } : { body: { items: [shared()] } },
    });
    renderWith(<ShareRequests />, services);
    expect(await screen.findByText("Shared down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/Mai wants to share an artifact/)).toBeTruthy();
    expect(screen.queryByText("Shared down.")).toBeNull();
  });
});
