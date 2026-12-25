import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { PublishRequests } from "./PublishRequests.tsx";
import { settle } from "./useSettled.ts";

const HOLD = settle.ms;
beforeEach(() => void (settle.ms = 0));
afterEach(() => void (settle.ms = HOLD));

/** Presses Allow in the n-th request once it has been in place long enough. */
async function allow(name: string, n = 0): Promise<void> {
  await waitFor(() => expect(screen.getAllByRole<HTMLButtonElement>("button", { name })[n]?.disabled).toBe(false));
  fireEvent.click(screen.getAllByRole("button", { name })[n]!);
}

describe("PublishRequests", () => {
  it("allows an agent's request, in the artifact page's words, and says what happened", async () => {
    const req = {
      id: "r1",
      artifact_id: "t_1",
      title: "Plan",
      session_id: "s",
      machine_id: "m",
      agent: "Codex",
      dest: "host",
      host: "Mutex",
      status: "open",
      created_at: 0,
    };
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req] } }),
      "POST /api/v1/publish-requests/r1/decide": () => ({ body: { status: "published" } }),
    });
    renderWith(<PublishRequests />, services);
    expect(await screen.findByText("Codex asks to publish “Plan” to Mutex")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Don't allow" })).toBeTruthy();
    await allow("Allow publishing");
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/r1/decide")[0]?.body).toEqual({ decision: "allow" }));
    await waitFor(() => expect(services.toaster.getState()?.text ?? "").toBe("Allowed. Published to Mutex"));
    expect(services.toaster.getState()?.undo).toBeUndefined();
    expect(screen.queryByText(/own words/)).toBeNull();
  });

  it("shows the agent's reason as plain text, marked unchecked, and takes back a no", async () => {
    const req = {
      ...{ id: "r1", artifact_id: "t_1", title: "Plan", session_id: "s", machine_id: "m", agent: "Codex" },
      ...{ dest: "person", to: "@mai", status: "open", created_at: 0, reason: "<b>finance</b> asked" },
    };
    let requests = [req];
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["undo-deny"] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests } }),
      "POST /api/v1/publish-requests/r1/decide": () => {
        requests = [];
        return { body: { status: "denied" } };
      },
      "POST /api/v1/publish-requests/r1/undo": () => {
        requests = [req];
        return { body: {} };
      },
    });
    renderWith(<PublishRequests />, services);
    expect(await screen.findByText("<b>finance</b> asked")).toBeTruthy();
    expect(screen.getByText(/own words, not checked/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(screen.queryByText("<b>finance</b> asked")).toBeNull());
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("Not sent. Codex is told no"));
    // Undo stays as long as the agent hears nothing.
    expect(services.toaster.getState()?.ms).toBe(10_000);
    services.toaster.undo();
    expect(await screen.findByText("<b>finance</b> asked")).toBeTruthy();
  });

  const asked = {
    ...{ id: "r1", artifact_id: "t_1", title: "Plan", session_id: "s", machine_id: "m", agent: "Codex" },
    ...{ dest: "person", to: "@mai", status: "open", created_at: 0, reason: "first reason" },
  };

  it("says why an Undo failed though the list is empty, and lets it be tried again", async () => {
    let requests: object[] = [asked];
    let down = true;
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["undo-deny"] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests } }),
      "POST /api/v1/publish-requests/r1/decide": () => {
        requests = [];
        return { body: {} };
      },
      "POST /api/v1/publish-requests/r1/undo": () => {
        if (down) return { status: 409, body: { error: { kind: "conflict", message: "the CLI was removed" } } };
        requests = [asked];
        return { body: {} };
      },
    });
    renderWith(<PublishRequests />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(services.toaster.getState()?.undo).toBeDefined());
    services.toaster.undo();
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("The CLI was removed."));
    down = false;
    services.toaster.undo();
    expect(await screen.findByText("first reason")).toBeTruthy();
  });

  it("says when Undo came so late that the agent may have heard the no", async () => {
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["undo-deny"] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [asked] } }),
      "POST /api/v1/publish-requests/r1/decide": () => ({ body: {} }),
      "POST /api/v1/publish-requests/r1/undo": () => ({ body: {} }),
    });
    renderWith(<PublishRequests />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(services.toaster.getState()?.undo).toBeDefined());
    // The message stayed, as it does under the pointer.
    const real = Date.now;
    const now = vi.spyOn(Date, "now").mockImplementation(() => real() + 14_000);
    services.toaster.undo();
    await waitFor(() => expect(services.toaster.getState()?.text).toMatch(/^It waits for you again\. Codex may have heard no already/));
    now.mockRestore();
  });

  it("offers no Undo on a server that has none", async () => {
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { server: "0.3.1" } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [asked] } }),
      "POST /api/v1/publish-requests/r1/decide": () => ({ body: {} }),
    });
    renderWith(<PublishRequests />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("Not sent. Codex is told no"));
    expect(services.toaster.getState()?.undo).toBeUndefined();
  });

  it("shows the reason the agent gives now, whatever order the answers come in", async () => {
    const answers: ((reason: string) => void)[] = [];
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () =>
        new Promise((done) => answers.push((reason) => done({ body: { requests: [{ ...asked, reason }] } }))),
    });
    let tell: (e?: ChangeEvent) => void = () => undefined;
    services.sync.onChange = (f) => {
      tell = f;
      return () => undefined;
    };
    renderWith(<PublishRequests />, services);
    act(() => tell({ seq: 1, at: 1, kind: "publish.changed" }));
    await waitFor(() => expect(answers).toHaveLength(2));
    await act(async () => answers[1]?.("second reason"));
    expect(await screen.findByText("second reason")).toBeTruthy();
    await act(async () => answers[0]?.("first reason"));
    expect(screen.getByText("second reason")).toBeTruthy();
    expect(screen.queryByText("first reason")).toBeNull();
  });

  it("names the version and Once or Keeps up to date, and Allow sends that version", async () => {
    const base = { artifact_id: "t_1", title: "Plan", session_id: "s", machine_id: "m", agent: "Codex", status: "open", created_at: 0 };
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({
        body: {
          requests: [
            { ...base, id: "r1", dest: "host", host: "Mutex", version: 4, sync: true },
            { ...base, id: "r2", dest: "person", to: "@mai", version: 4 },
          ],
        },
      }),
      "POST /api/v1/publish-requests/r1/decide": () => ({ body: { status: "published" } }),
    });
    renderWith(<PublishRequests />, services);
    expect(await screen.findByText("Version 4 · Keeps up to date")).toBeTruthy();
    expect(screen.getByText("Version 4 · Once")).toBeTruthy();
    await allow("Allow publishing");
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/r1/decide")[0]?.body).toEqual({ decision: "allow", version: 4 }));
  });

  it("says how many pages go out, and nothing about pages without them", async () => {
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({
        body: {
          requests: [
            { ...asked, version: 2, pages: 5 },
            { ...asked, id: "r2", title: "Budget", version: 1 },
          ],
        },
      }),
    });
    renderWith(<PublishRequests />, services);
    expect((await screen.findByText("All 5 pages are shared, also folded parts.")).closest("li")?.textContent).toContain("Plan");
    expect(screen.getAllByText(/pages are shared/)).toHaveLength(1);
  });

  it("says a refusal in the request it is about", async () => {
    const two = [asked, { ...asked, id: "r2", title: "Budget" }];
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: two } }),
      "POST /api/v1/publish-requests/r2/decide": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "this changed while the request waited" } },
      }),
    });
    renderWith(<PublishRequests />, services);
    await screen.findByText(/Budget/);
    await allow("Allow sending", 1);
    expect((await screen.findByText(/This changed/i)).closest("li")?.textContent).toContain("Budget");
  });
});
