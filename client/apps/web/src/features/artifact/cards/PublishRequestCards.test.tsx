import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { settle } from "../../sharing/useSettled.ts";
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

const HOLD = settle.ms;
beforeEach(() => void (settle.ms = 0));
afterEach(() => void (settle.ms = HOLD));

/** Presses Allow once the card has been in place long enough. */
async function allow(name: string): Promise<void> {
  await waitFor(() => expect(screen.getAllByRole<HTMLButtonElement>("button", { name })[0]?.disabled).toBe(false));
  fireEvent.click(screen.getAllByRole("button", { name })[0]!);
}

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
    await allow("Allow sending");
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/pr1/decide")[0]?.body).toEqual({ decision: "allow" }));
    // The copy is out: an allow has no Undo. A request without a reason shows no quote.
    await waitFor(() => expect(notify.done).toHaveBeenCalled());
    expect(notify.done).toHaveBeenCalledWith("Sent to mai@acme.dev in your name", undefined, undefined);
    expect(screen.queryByText(/own words/)).toBeNull();
  });

  it("shows the agent's reason as plain text, marked unchecked", async () => {
    const reason = '<img src=x onerror="alert(1)"> **finance** asked';
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req({ dest: "host", host: "Mutex", reason })] } }),
    });
    const { container } = renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    expect((await screen.findByText(/Written by the agent, not verified/)).closest("blockquote")?.textContent).toContain(`“${reason}”`);
    expect(container.querySelector("blockquote img, blockquote strong")).toBeNull();
  });

  it("says how many pages go public, and nothing about pages without them", async () => {
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({
        body: {
          requests: [
            req({ dest: "host", host: "Mutex", version: 2, pages: 5 }),
            req({ id: "pr2", dest: "person", to: "@mai", version: 2 }),
          ],
        },
      }),
    });
    renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    expect((await screen.findByText("All 5 pages are shared, including collapsed parts.")).closest("section")?.textContent).toContain(
      "Mutex",
    );
    expect(screen.getAllByText(/pages are shared/)).toHaveLength(1);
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
    await waitFor(() => expect(notify.done).toHaveBeenCalledWith("Not published.", expect.any(Function), 10_000));
    await act(async () => notify.done.mock.lastCall?.[1]?.());
    expect(f.of("POST", "/api/v1/publish-requests/pr1/undo")).toHaveLength(1);
    expect(await screen.findByRole("button", { name: "Don't allow" })).toBeTruthy();
  });

  it("names the version and Once or Keeps up to date, and Allow sends that version", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({
        body: {
          requests: [
            req({ dest: "person", to: "mai@acme.dev", version: 2 }),
            req({ id: "pr2", dest: "host", host: "Mutex", version: 2, sync: true }),
          ],
        },
      }),
      "POST /api/v1/publish-requests/pr1/decide": () => ({ body: {} }),
    });
    renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    expect(await screen.findByText("Version 2 · Once")).toBeTruthy();
    expect(screen.getByText("Version 2 · Keeps up to date")).toBeTruthy();
    await allow("Allow sending");
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/pr1/decide")[0]?.body).toEqual({ decision: "allow", version: 2 }));
  });

  it("shows the newer version when the server refuses the one it showed, to decide again", async () => {
    let version = 1;
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req({ dest: "host", host: "Mutex", version })] } }),
      "POST /api/v1/publish-requests/pr1/decide": () => {
        if (version === 2) return { body: {} };
        version = 2;
        return {
          status: 409,
          body: { error: { kind: "conflict", message: "this changed while the request waited: it is now version 2" } },
        };
      },
    });
    const notify = { done: vi.fn(), changed: vi.fn() };
    renderWith(<PublishRequestCards artifactId="t_1" notify={notify} />, services);
    expect(await screen.findByText("Version 1 · Once")).toBeTruthy();
    await allow("Allow publishing");
    expect(await screen.findByText("Version 2 · Once")).toBeTruthy();
    expect(screen.getByText(/it is now version 2/)).toBeTruthy();
    expect(notify.done).not.toHaveBeenCalled();
    await allow("Allow publishing");
    await waitFor(() => expect(notify.done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/publish-requests/pr1/decide").map((c) => c.body)).toEqual([
      { decision: "allow", version: 1 },
      { decision: "allow", version: 2 },
    ]);
  });

  it("a second tap does nothing to the version, or the request, that just moved under it", async () => {
    let requests: { id: string; version?: number }[] = [
      req({ dest: "host", host: "Mutex", version: 1 }),
      req({ id: "pr2", dest: "host", host: "Mutex", version: 1, sync: true }),
    ];
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests } }),
      "POST /api/v1/publish-requests/pr1/decide": () => {
        if (requests[0]?.version === 2) {
          requests = requests.slice(1);
          return { body: {} };
        }
        requests = requests.map((r) => ({ ...r, version: 2 }));
        return { status: 409, body: { error: { kind: "conflict", message: "it is now version 2" } } };
      },
    });
    renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    const first = () => screen.getAllByRole<HTMLButtonElement>("button", { name: "Allow publishing" })[0]!;
    await screen.findByText("Version 1 · Once");
    await waitFor(() => expect(first().disabled).toBe(false));
    settle.ms = 60_000;
    fireEvent.click(first());
    await screen.findByText("Version 2 · Once");
    // The refusal stands in the card it is about.
    expect(screen.getByText(/it is now version 2/i).closest("section")?.textContent).toContain("Version 2 · Once");
    await waitFor(() => expect(screen.getAllByRole<HTMLButtonElement>("button", { name: "Don't allow" })[0]?.disabled).toBe(false));
    expect(first().disabled).toBe(true);
    fireEvent.click(first());
    expect(f.of("POST", "/api/v1/publish-requests/pr1/decide")).toHaveLength(1);
  });

  it("reads the requests again when a version is posted", async () => {
    let version = 1;
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req({ dest: "host", version, number: version })] } }),
    });
    let tell: (e?: ChangeEvent) => void = () => undefined;
    services.sync.onChange = (f) => {
      tell = f;
      return () => undefined;
    };
    renderWith(<PublishRequestCards artifactId="t_1" notify={{ done: vi.fn(), changed: vi.fn() }} />, services);
    await screen.findByText("Version 1 · Once");
    version = 2;
    act(() => tell({ seq: 1, at: 1, kind: "post.added" }));
    expect(await screen.findByText("Version 2 · Once")).toBeTruthy();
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
