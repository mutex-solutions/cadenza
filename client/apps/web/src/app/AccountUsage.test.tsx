import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import AccountUsage from "./AccountUsage.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";

const path = "/api/v1/account/usage";
const totals = (artifacts: number) => ({ body: { artifacts, bytes: 0, max_artifacts: 5, max_bytes: 0, machines: 1 } });

it("shows current usage when the account tab gets focus again", async () => {
  let n = 4;
  const { services } = makeServices({ [`GET ${path}`]: () => totals(n) });
  renderWith(<AccountUsage />, services);
  await screen.findByText("4 of 5");
  fireEvent(window, new Event("blur"));
  n = 5;
  fireEvent(window, new Event("focus"));
  expect(await screen.findByText("5 of 5")).toBeTruthy();
});

it("reads usage after reconnect if Settings opened offline", async () => {
  let online = false;
  const { services, f } = makeServices({
    [`GET ${path}`]: () => {
      if (!online) throw new TypeError("Failed to fetch");
      return totals(5);
    },
  });
  renderWith(<AccountUsage />, services);
  await waitFor(() => expect(f.of("GET", path)).toHaveLength(1));
  expect(screen.getByText("Usage unavailable")).toBeTruthy();
  online = true;
  fireEvent(window, new Event("online"));
  expect(await screen.findByText("5 of 5")).toBeTruthy();
});

it("labels both readings before usage arrives", () => {
  const { services } = makeServices({ [`GET ${path}`]: () => totals(5) });
  renderWith(<AccountUsage />, services);
  expect(screen.getByText("Artifacts")).toBeTruthy();
  expect(screen.getByText("Stored files")).toBeTruthy();
  expect(screen.queryByRole("meter")).toBeNull();
});

it("puts the warning before other limits", async () => {
  const { services } = makeServices({
    [`GET ${path}`]: () => ({ body: { ...totals(5).body, limits: { streams: 20 } } }),
  });
  renderWith(<AccountUsage />, services);
  const notice = await screen.findByText(/limit reached/);
  expect(notice.compareDocumentPosition(screen.getByText("Other limits")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});
