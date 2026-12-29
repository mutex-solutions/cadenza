// An artifact that couldn't be loaded opens once the server answers again.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { openArtifact, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));

describe("back online", () => {
  it("loads the artifact again by itself when the browser comes back online", async () => {
    let offline = true;
    const { f } = openArtifact(threadView("t1"), {
      "GET /api/v1/artifacts/t1/access": () => {
        if (offline) throw new Error("offline");
        return { body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 } };
      },
    });
    expect(await screen.findByText(/Can't reach the Cadenza server/)).toBeTruthy();
    const before = f.of("GET", "/api/v1/threads/t1").length;
    offline = false;
    act(() => void window.dispatchEvent(new Event("online")));
    await waitFor(() => expect(screen.queryByText(/Can't reach the Cadenza server/)).toBeNull());
    expect(f.of("GET", "/api/v1/threads/t1").length).toBeGreaterThan(before);
  });

  it("Try again really fetches again, and a first load that failed opens once it works", async () => {
    let offline = true;
    const view = threadView("t1");
    const { f } = openArtifact(view, {
      "GET /api/v1/threads/t1": () => {
        if (offline) throw new Error("offline");
        return { body: view };
      },
    });
    const retry = await screen.findByRole("button", { name: "Try again" });
    offline = false;
    fireEvent.click(retry);
    expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/threads/t1").length).toBeGreaterThanOrEqual(2);
  });

  it("opens by itself once the server answers again", async () => {
    let down = true;
    const view = threadView("t1");
    const answer = (body: unknown) => () => {
      if (down) throw new Error("down");
      return { body };
    };
    const { services } = openArtifact(view, {
      "GET /api/v1/threads/t1": answer(view),
      "GET /api/v1/events": answer({ events: [], last: 1 }),
      "GET /api/v1/threads": answer({ threads: [] }),
    });
    services.sync.start();
    await screen.findByRole("button", { name: "Try again" });
    await waitFor(() => expect(services.sync.getState().connection).toBe("offline"));
    down = false;
    services.sync.stop();
    services.sync.start();
    expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
    services.sync.stop();
  });
});
