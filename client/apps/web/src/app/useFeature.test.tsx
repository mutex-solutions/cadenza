// What the server can do is known from the start, also while it is away: as it said last, to this browser.
import { cleanup, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { forgetAccount } from "./forgetAccount.ts";
import type { Services } from "./services.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";
import { useFeature } from "./useFeature.ts";

const Offer = () => <p>{useFeature("drawings") ? "New drawing" : "nothing"}</p>;
const offered = () => screen.queryByText("New drawing") !== null;

/** A new page of the app. features: what its server says; none when it is away. */
function open(features?: string[], more: Partial<Services> = {}) {
  cleanup();
  const answer = () => {
    if (!features) throw new TypeError("Failed to fetch");
    return { body: { server: "0.4.1", features } };
  };
  const { services, f } = makeServices({ "GET /api/v1/version": answer });
  renderWith(<Offer />, { ...services, ...more });
  return { services, asked: () => waitFor(() => expect(f.of("GET", "/api/v1/version")).toHaveLength(1)) };
}

it("offers what the server had last in an app opened while it is away", async () => {
  await open().asked();
  expect(offered()).toBe(false);
  open(["drawings"]);
  await waitFor(() => expect(offered()).toBe(true));
  open();
  expect(offered()).toBe(true);
});

it("takes it back once the server says that it has it no more, also for the next time", async () => {
  open(["drawings"]);
  await waitFor(() => expect(offered()).toBe(true));
  open(["notes"]);
  await waitFor(() => expect(offered()).toBe(false));
  await open().asked();
  expect(offered()).toBe(false);
});

it("doesn't take another server's word for it, nor one from before somebody else signed in", async () => {
  const { services } = open(["drawings"]);
  await waitFor(() => expect(offered()).toBe(true));
  open(undefined, { source: { id: "work" } as Services["source"] });
  expect(offered()).toBe(false);
  await forgetAccount(services);
  open();
  expect(offered()).toBe(false);
});
