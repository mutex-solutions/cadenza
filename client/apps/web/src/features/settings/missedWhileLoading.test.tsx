/** Settings told that changes may have been missed while its first read is still on the way. */
import { act, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { useSettings } from "./useSettings.ts";

function Computers() {
  return <p>{useSettings().state.machines.map((m) => m.name)}</p>;
}

it("shows a computer connected after the first read left the server and before it arrived", async () => {
  let arrive = () => {};
  let asked = 0;
  const { services } = makeServices({
    "GET /api/v1/access": () => ({ body: { level: 1 } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
    "GET /api/v1/grants": () => ({ body: { grants: [] } }),
    "GET /api/v1/mutes": () => ({ body: { mutes: [] } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/library": () => ({ body: { items: [], as_of: 1 } }),
    "GET /api/v1/machines": () => {
      if (++asked > 1) return { body: { machines: [{ id: "m1", name: "vm0", created_at: 1, last_seen_at: 1, sessions: 0 }] } };
      return new Promise((go) => (arrive = () => go({ body: { machines: [] } })));
    },
  });
  let missed = () => {};
  renderWith(<Computers />, { ...services, onChange: (tell) => ((missed = tell), () => {}) });
  await waitFor(() => expect(asked).toBe(1));
  act(() => missed());
  await act(async () => arrive());
  expect(await screen.findByText("vm0")).toBeTruthy();
});
