// A cold visit: the live connection should not take a download slot from the first rows.
import { screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { libItem, libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

it("gives the first rows priority over loading live updates", async () => {
  const list = Promise.withResolvers<ReturnType<typeof libPage>>();
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false } }),
    "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
    "GET /api/v1/library": () => list.promise,
    "GET /api/v1/shared": () => ({ body: { items: [] } }),
  });
  const start = vi.spyOn(services.sync, "start");
  renderWith(<App />, services);
  await screen.findByRole("searchbox");
  expect(start).not.toHaveBeenCalled();
  list.resolve(libPage([libItem("t1", { title: "Early plan" })]));
  expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
  await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
});
