import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import type { Notify } from "../notify.ts";
import { PublishRequestCards } from "./PublishRequestCards.tsx";

const req = (x: object) => ({
  id: "pr1",
  artifact_id: "t_1",
  session_id: "s",
  machine_id: "m",
  agent: "claude-code",
  status: "open",
  created_at: 0,
  ...x,
});

describe("publish and send request cards", () => {
  it("asks about sending this artifact to a person, and allows it", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({
        body: { requests: [req({ dest: "person", to: "mai@acme.dev" }), req({ id: "pr2", artifact_id: "t_2", dest: "host" })] },
      }),
      "POST /api/v1/publish-requests/pr1/decide": () => ({ body: {} }),
    });
    const notify = { done: vi.fn(), changed: vi.fn() };
    renderWith(<PublishRequestCards artifactId="t_1" notify={notify} />, services);
    expect(await screen.findByText("Claude Code wants to send it")).toBeTruthy();
    expect(screen.queryByText(/wants to publish/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Allow sending" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/pr1/decide")[0]?.body).toEqual({ decision: "allow" }));
    // The copy is out: an allow has no Undo. A request without a reason shows no quote.
    await waitFor(() => expect(notify.done).toHaveBeenCalled());
    expect(notify.done).toHaveBeenCalledWith("Allowed. Sent to mai@acme.dev as from you, sent by Claude Code", undefined);
    expect(screen.queryByText(/own words/)).toBeNull();
  });

  it("shows the agent's reason as plain text, marked unchecked", async () => {
    const reason = '<img src=x onerror="alert(1)"> **finance** asked';
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req({ dest: "host", host: "Mutex", reason })] } }),
    });
    const { container } = renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    expect((await screen.findByText(/own words, not checked/)).closest("blockquote")?.textContent).toContain(`“${reason}”`);
    expect(container.querySelector("blockquote img, blockquote strong")).toBeNull();
  });

  it("Undo after Don't allow brings the request back", async () => {
    let requests = [req({ dest: "host", host: "Mutex" })];
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["undo-deny"] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests } }),
      "POST /api/v1/publish-requests/pr1/decide": () => {
        requests = [];
        return { body: {} };
      },
      "POST /api/v1/publish-requests/pr1/undo": () => {
        requests = [req({ dest: "host", host: "Mutex" })];
        return { body: {} };
      },
    });
    const notify = { done: vi.fn<Notify["done"]>(), changed: vi.fn() };
    renderWith(<PublishRequestCards artifactId="t_1" notify={notify} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Don't allow" })).toBeNull());
    await waitFor(() => expect(notify.done).toHaveBeenCalledWith("Not published. Claude Code is told no", expect.any(Function)));
    await act(async () => notify.done.mock.lastCall?.[1]?.());
    expect(f.of("POST", "/api/v1/publish-requests/pr1/undo")).toHaveLength(1);
    expect(await screen.findByRole("button", { name: "Don't allow" })).toBeTruthy();
  });

  it("says which keys answer it: a allows, n doesn't", async () => {
    const { services } = makeServices({ "GET /api/v1/publish-requests": () => ({ body: { requests: [req({ dest: "host" })] } }) });
    renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    const allow = await screen.findByRole("button", { name: "Allow publishing" });
    expect(allow.getAttribute("aria-keyshortcuts")).toBe("a");
    expect(allow.textContent).toBe("Allow publishinga");
    expect(screen.getByRole("button", { name: "Don't allow" }).getAttribute("aria-keyshortcuts")).toBe("n");
  });
});
