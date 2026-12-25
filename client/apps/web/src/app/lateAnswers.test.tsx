/** Two reads run at the start: an older answer that comes last must not replace the newer one. */
import { act, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useArtifactAccess } from "../features/artifact/useArtifactAccess.ts";
import { DevicesSection } from "../features/settings/DevicesSection.tsx";
import { ShareRequests } from "../features/sharing/ShareRequests.tsx";
import { DevicesPanel } from "../features/signin/DevicesPanel.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";

function Machines() {
  return <p>{useArtifactAccess("t1").names.machines.map((m) => m.name)}</p>;
}

const request = { id: "s1", from: { name: "New one" }, state: "request", kind: "post", title: "Plan", created_at: 1 };
const device = { id: "d1", name: "New one", kind: "browser", created_at: 1, last_used_at: 1, last_seen_at: 1 };

const screens: [name: string, ui: ReactNode, path: string, before: unknown, after: unknown][] = [
  ["a share request", <ShareRequests />, "/api/v1/shared", { items: [] }, { items: [request] }],
  ["a signed-in browser", <DevicesPanel say={() => undefined} />, "/api/v1/auth/devices", { devices: [] }, { devices: [device] }],
  ["an approved browser", <DevicesSection say={() => undefined} />, "/api/v1/trusted-devices", { devices: [] }, { devices: [device] }],
  [
    "a computer that can read an artifact",
    <Machines />,
    "/api/v1/machines",
    { machines: [] },
    { machines: [{ id: "m1", name: "New one" }] },
  ],
];

describe("when the first, older answer comes last", () => {
  it.each(screens)("%s stays", async (_, ui, path, before, after) => {
    let late = () => {};
    let asked = 0;
    const { services } = makeServices({
      "GET /api/v1/artifacts/t1/access": () => ({ body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 } }),
      "GET /api/v1/access": () => ({ body: { level: 2 } }),
      "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
      "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
      [`GET ${path}`]: () => {
        if (++asked > 1) return { body: after };
        return new Promise((go) => (late = () => go({ body: before })));
      },
    });
    let missed = () => {};
    renderWith(ui, { ...services, onChange: (tell) => ((missed = tell), () => {}) });
    await waitFor(() => expect(asked).toBe(1));
    act(() => missed());
    expect(await screen.findByText(/New one/)).toBeTruthy();
    await act(async () => {
      late();
      await new Promise((r) => setTimeout(r, 0));
    });
    expect(screen.queryByText(/New one/)).not.toBeNull();
  });
});
