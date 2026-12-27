/** An interrupted check of an older source must not strand the owner's questions. */
import { act, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { heardFeatures } from "@cadenza/app-state";
import Mentions from "./Mentions.tsx";

it.each([503, 404])("checks again on resync after a temporary failure, not a missing endpoint (%s)", async (status) => {
  let tries = 0;
  let settled = false;
  const person = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "example.test" };
  const { services } = makeServices({
    "GET /api/v1/settings/mentions": () =>
      ++tries === 1
        ? { status, body: { error: { kind: status === 404 ? "not_found" : "unavailable", message: "unavailable" } } }
        : { body: { level: "view" } },
    "GET /api/v1/artifacts/t1/sharing": () => ({ body: { role: "owner", people: [] } }),
    "GET /api/v1/artifacts/t1/mentions": () => ({
      body: { items: settled ? [] : [{ person, by_kind: "agent", remember: true, excerpt: "Ask @mai" }] },
    }),
  });
  const listeners = new Set<Parameters<typeof services.onChange>[0]>();
  services.onChange = (fn) => {
    listeners.add(fn);
    return () => listeners.delete(fn);
  };
  await act(async () => {
    renderWith(
      <Mentions
        id="t1"
        hasRoster={false}
        column={{ current: document.createElement("div") }}
        names={{ sessions: [], machines: [] }}
        refresh={() => {}}
      />,
      services,
    );
  });
  expect(tries).toBe(1);
  await act(async () => {
    for (const fn of [...listeners]) fn();
  });
  if (status === 503) expect(screen.getByText(/future mentions/)).toBeTruthy();
  expect(tries).toBe(status === 503 ? 2 : 1);
  expect(!!screen.queryByRole("region", { name: /wants to share this with @mai/ })).toBe(status === 503);
  if (status === 503) {
    settled = true;
    await act(async () => {
      for (const fn of [...listeners]) fn({ seq: 1, kind: "sharing.changed", thread: "t2", ref: "mention-shared:o_mai", at: 1 });
    });
    expect(screen.queryByText(/future mentions/)).toBeNull();
  }
});

it("waits for the pending membership read on a sharing server", async () => {
  let probes = 0;
  const { services } = makeServices({
    "GET /api/v1/settings/mentions": () => {
      probes++;
      return { body: { level: "view" } };
    },
  });
  heardFeatures(services.client, ["share"]);
  await act(async () => {
    const column = { current: document.createElement("div") };
    const names = { sessions: [], machines: [] };
    renderWith(<Mentions id="t1" hasRoster={false} column={column} names={names} refresh={() => {}} />, services);
  });
  expect(probes).toBe(0);
});
