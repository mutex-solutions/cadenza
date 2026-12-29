// The message every screen shares says so too when an artifact can't open because the server is away.
import { ApiError } from "@cadenza/app-transport";
import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ServerAway } from "../../../app/ServerAway.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import type { Services } from "../../../app/services.tsx";
import { ArtifactLoading } from "../ArtifactLoading.tsx";
import { openArtifact, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));
afterEach(() => vi.restoreAllMocks());

const line = () => document.querySelector(".toast.away")!.textContent;
const AWAY = "Can't reach the server. Cadenza keeps trying.";

it("says that the server is away beside Try again, asks nothing for it, and is gone once the artifact opens", async () => {
  const asked = vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
  let down = true;
  const view = threadView("t1");
  const { services } = openArtifact(view, {
    "GET /api/v1/threads/t1": () => {
      if (down) throw new Error("down");
      return { body: view };
    },
  });
  render(<ServerAway />);
  expect(await screen.findByRole("button", { name: "Try again" })).toBeTruthy();
  await waitFor(() => expect(line()).toContain(AWAY));
  expect(asked).not.toHaveBeenCalled();
  down = false;
  act(() => void services.sync.start());
  expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
  await waitFor(() => expect(line()).toBe(""));
  services.sync.stop();
});

/** The page in place of an artifact that failed with this error, while the server gives no answer. */
function failed(error: ApiError, more: Partial<Services> = {}) {
  const { services } = makeServices({});
  const state = { ...services.sync.getState(), connection: "offline" as const };
  vi.spyOn(services.sync, "getState").mockReturnValue(state);
  render(<ServerAway />);
  return renderWith(<ArtifactLoading id="t1" error={error} retry={() => {}} />, { ...services, ...more });
}
const offline = new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0);

it("goes when the artifact is left", () => {
  const { unmount } = failed(offline);
  expect(line()).toContain(AWAY);
  unmount();
  expect(line()).toBe("");
});

it.each([
  ["an artifact that is gone", new ApiError("not_found", "no such artifact", 404), {}],
  ["an artifact of another server, which has a line of its own", offline, { source: {} as Services["source"] }],
])("says nothing of %s", (_, error, more) => {
  failed(error, more);
  expect(line()).toBe("");
});
