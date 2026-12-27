import { act, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import LibraryPage from "./LibraryPage.tsx";
import { libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";

it("an empty library changes by itself when a computer is paired while it is open, also when that was missed offline", async () => {
  let machines: unknown[] = [];
  const { services } = makeServices({
    "GET /api/v1/shared": () => ({ body: { items: [] } }),
    "GET /api/v1/library": () => libPage([]),
    "GET /api/v1/machines": () => ({ body: { machines } }),
  });
  const told = new Set<(e?: ChangeEvent) => void>();
  const tell = (e?: ChangeEvent) => act(() => told.forEach((hear) => hear(e)));
  const onChange: typeof services.onChange = (hear) => {
    told.add(hear);
    return () => told.delete(hear);
  };
  renderWith(<LibraryPage />, { ...services, onChange });
  expect(await screen.findByText("Nothing here yet.")).toBeTruthy();
  machines = [{ id: "m_1", name: "vm-03", last_seen_at: Date.now() }];
  tell({ seq: 1, kind: "machine.changed", at: 1 });
  expect(await screen.findByText("Your CLI is paired.")).toBeTruthy();
  machines = [];
  tell();
  expect(await screen.findByText("Nothing here yet.")).toBeTruthy();
});
